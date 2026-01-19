package videosnap

import (
	redis "api-service/config"
	"api-service/lib/desks"
	"api-service/lib/videosnap/setting"
	storeconfig "api-service/lib/videosnap/store.config"
	"api-service/utils"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Global variables for FFmpeg process management and throttling
var (
	activeFFmpegPids       = make(map[string]uint) // Tracks currently active FFmpeg PIDs
	pidMutex               sync.Mutex              // Mutex for activeFFmpegPids map
	maxFFmpegProcesses     = 160                   // Max concurrent FFmpeg processes allowed
	currentFFmpegProcesses int                     // Current count of running FFmpeg processes
	processMutex           sync.Mutex              // Mutex for currentFFmpegProcesses counter
)

func killFfmpegProcess1(processId uint, preKillDelay time.Duration) error {
	if processId == 0 {
		return nil
	}
	proc, err := os.FindProcess(int(processId))
	if err != nil {
		return nil // Process already gone or invalid PID
	}
	// Attempt graceful shutdown with SIGINT
	if err := proc.Signal(syscall.SIGINT); err != nil && err.Error() != "os: process already finished" {
		utils.ErrorLog(nil, fmt.Sprintf("Failed to send SIGINT to PID %d: %v", processId, err.Error()))
	}
	time.Sleep(1500 * time.Millisecond)
	if err := proc.Signal(syscall.Signal(0)); err == nil {
		if err := proc.Kill(); err != nil {
			utils.ErrorLog(nil, fmt.Sprintf("Failed to forcefully kill PID %d: %v", processId, err.Error()))
			return err
		}
		utils.InfoLog(fmt.Sprintf("Forcefully killed FFmpeg process with PID %d.", processId), "FFmpeg Kill Success")
	} else {
		utils.InfoLog(fmt.Sprintf("FFmpeg process with PID %d exited gracefully or was already gone.", processId), "FFmpeg Kill Info")
	}
	return nil
}
func killFfmpegProcess_(processId uint, preKillDelay time.Duration) error {
	if processId == 0 {
		return nil // Safely exit if no valid PID is provided
	}

	proc, err := os.FindProcess(int(processId))
	if err != nil {
		// Log that we can't find the process, likely it already exited
		utils.InfoLog(fmt.Sprintf("FFmpeg process with PID %d not found (possibly already exited).", processId), "FFmpeg Kill Info")
		return nil
	}

	// 1. Apply the pre-kill delay for video buffer flushing (if set).
	if preKillDelay > 0 {
		utils.InfoLog(fmt.Sprintf("Applying %s delay before terminating PID %d to flush buffer.", preKillDelay, processId), "FFmpeg Delay")
		time.Sleep(preKillDelay)
	}

	// 2. Attempt a graceful shutdown using SIGINT (like pressing Ctrl+C).
	// This is crucial for FFmpeg to finalize the output file.
	if err := proc.Signal(syscall.SIGINT); err != nil && err.Error() != "os: process already finished" {
		utils.ErrorLog(nil, fmt.Sprintf("Failed to send SIGINT to PID %d: %v", processId, err.Error()))
	}

	// 3. Wait a short fixed time to allow SIGINT to be processed.
	time.Sleep(500 * time.Millisecond)

	// 4. Check if the process is still alive and forcefully kill if necessary.
	// Signal(0) checks process existence without sending another signal.
	if err := proc.Signal(syscall.Signal(0)); err == nil {
		if err := proc.Kill(); err != nil {
			utils.ErrorLog(nil, fmt.Sprintf("Failed to forcefully kill PID %d: %v", processId, err.Error()))
			return err
		}
		utils.InfoLog(fmt.Sprintf("Forcefully killed FFmpeg process with PID %d.", processId), "FFmpeg Kill Success")
	} else {
		// Process is gone, meaning SIGINT worked or it was dead before the call.
		utils.InfoLog(fmt.Sprintf("FFmpeg process with PID %d exited gracefully.", processId), "FFmpeg Kill Info")
	}
	return nil
}

func killFfmpegProcess(pid uint, preKillDelay time.Duration) error {
	if pid == 0 {
		return fmt.Errorf("invalid PID: %d", pid)
	}

	intPID := int(pid)
	proc, err := os.FindProcess(intPID)
	if err != nil {
		return fmt.Errorf("cannot find process %d: %v", pid, err)
	}

	if runtime.GOOS == "windows" {
		// Windows doesn't support signals — just force kill
		if err := proc.Kill(); err != nil {
			return fmt.Errorf("failed to kill process %d: %v", pid, err)
		}
		fmt.Printf("[OK] FFmpeg process %d killed (Windows)\n", pid)
		return nil
	}

	// Unix-like systems: Try graceful shutdown
	fmt.Printf("[INFO] Sending SIGINT to FFmpeg PID %d\n", pid)
	_ = proc.Signal(syscall.SIGINT)
	time.Sleep(1000 * time.Millisecond)

	// Check if process still alive
	if err := syscall.Kill(intPID, 0); err == nil {
		fmt.Printf("[WARN] FFmpeg PID %d still alive, sending SIGKILL...\n", pid)
		if err := proc.Kill(); err != nil {
			return fmt.Errorf("failed to force kill PID %d: %v", pid, err)
		}
		fmt.Printf("[OK] Forcefully killed FFmpeg process %d\n", pid)
	} else {
		fmt.Printf("[OK] FFmpeg process %d exited gracefully.\n", pid)
	}

	return nil
}
func killFfmpegProcess3(pid uint, preKillDelay time.Duration) error {
	if pid == 0 {
		return fmt.Errorf("invalid PID: %d", pid)
	}

	intPID := int(pid)
	proc, err := os.FindProcess(intPID)
	if err != nil {
		return fmt.Errorf("cannot find process %d: %v", pid, err)
	}

	// ---- Windows: no signals, just kill ----
	if runtime.GOOS == "windows" {
		if err := proc.Kill(); err != nil {
			if isNoSuchProcessErr(err) {
				return nil
			}
			return fmt.Errorf("failed to kill process %d: %v", pid, err)
		}
		fmt.Printf("[OK] FFmpeg process %d killed (Windows)\n", pid)
		return nil
	}

	// ---- Unix-like systems ----
	fmt.Printf("[INFO] Sending SIGINT to FFmpeg PID %d\n", pid)
	_ = proc.Signal(syscall.SIGINT) // Ask FFmpeg to stop gracefully

	// Wait up to 1 second for FFmpeg to finalize and exit
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(intPID, 0); err != nil {
			fmt.Printf("[OK] FFmpeg PID %d exited gracefully.\n", pid)
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Still alive → force kill
	fmt.Printf("[WARN] FFmpeg PID %d still alive, sending SIGKILL...\n", pid)
	if err := proc.Kill(); err != nil {
		if isNoSuchProcessErr(err) {
			return nil
		}
		return fmt.Errorf("failed to force kill PID %d: %v", pid, err)
	}
	fmt.Printf("[OK] Forcefully killed FFmpeg process %d\n", pid)
	return nil
}

// helper to detect "no such process"
func isNoSuchProcessErr(err error) bool {
	if err == nil {
		return false
	}
	if errno, ok := err.(syscall.Errno); ok && errno == syscall.ESRCH {
		return true
	}
	s := err.Error()
	return s == "os: process already finished" || s == "process already finished"
}

// SnapShootImage captures a single image from a video stream and stops any ongoing video recording.
func SnapShootImage(gameNo string, streamkey string) {
	processMutex.Lock()
	if currentFFmpegProcesses >= maxFFmpegProcesses {
		processMutex.Unlock()
		utils.WarnLog(fmt.Sprintf("SnapShootImage: Too many FFmpeg processes running (%d/%d). Skipping image snap for %s:%s.",
			currentFFmpegProcesses, maxFFmpegProcesses, streamkey, gameNo), string(utils.ErrorMessage))
		return // Return if busy
	}
	currentFFmpegProcesses++ // Increment counter before starting
	processMutex.Unlock()
	// Get config stream from Redis
	redisDeskKey := fmt.Sprintf("deskSetting:table:%s", streamkey)
	tableSetting, err := redis.Get(redisDeskKey)
	if err != nil {
		utils.WarnLog(fmt.Sprintf("SnapShootImage: [Skipped] No data from Redis for key %s: %v", redisDeskKey, err), string(utils.ErrorMessage))
	}
	var tableSnapSetting desks.DeskSettingResponseDTO
	if tableSetting != "" { // Check if data exists before unmarshaling
		if err := json.Unmarshal([]byte(tableSetting), &tableSnapSetting); err != nil {
			utils.WarnLog(fmt.Sprintf("SnapShootImage: [Skipped] Unable to unmarshal desk setting from Redis for key %s: %v", redisDeskKey, err), string(utils.ErrorMessage))
		}
	}

	var Server_ID uint
	if tableSnapSetting.DeskStreamServer != 0 {
		Server_ID = tableSnapSetting.DeskStreamServer
	} else {
		utils.InfoLog("Process using default stream server id=1", "") // Corrected logging argument
		Server_ID = 1
	}

	redisServerKey := fmt.Sprintf("videoSetting:server:%d", Server_ID)
	videoConfig, err := redis.Get(redisServerKey)
	if err != nil {
		utils.ErrorLog(nil, fmt.Sprintf("SnapShootImage: Failed to get server config from Redis for key %s: %v", redisServerKey, err.Error()))
		return
	}
	if videoConfig == "" { // Handle case where video config is empty
		utils.ErrorLog(nil, fmt.Sprintf("SnapShootImage: Video settings from Redis for key %s are empty", redisServerKey))
		return
	}

	var videoSnapSetting setting.VideoSnapSettingResponseDTO
	if err := json.Unmarshal([]byte(videoConfig), &videoSnapSetting); err != nil {
		utils.ErrorLog(nil, fmt.Sprintf("SnapShootImage: Failed to unmarshal video settings: %v", err.Error()))
		return
	}

	// --- Path and Time Calculations ---
	currentDate := time.Now().Format("20060102")
	var outputDir string
	var ImageOutputPath string
	var VideoOutputPath string // Declare VideoOutputPath here for use in upload

	VideoAddr := fmt.Sprintf("%s%s%s", videoSnapSetting.Rtmp, streamkey, videoSnapSetting.Prefix)

	if videoSnapSetting.FileName == "no" || videoSnapSetting.FileName == "" {
		outputDir = fmt.Sprintf("%s/%s/%s", videoSnapSetting.OutputPath, currentDate, streamkey)
		ImageOutputPath = fmt.Sprintf("%s/%s/%s/%s.jpeg",
			videoSnapSetting.OutputPath,
			currentDate,
			streamkey,
			gameNo,
		)
		VideoOutputPath = fmt.Sprintf("%s/%s/%s/%s.mp4", // Path for the video file
			videoSnapSetting.OutputPath,
			currentDate,
			streamkey,
			gameNo,
		)
	} else {
		// This path implies outputDir should also follow streamkey/gameNo structure for consistency
		outputDir = fmt.Sprintf("%s/%s/%s", videoSnapSetting.OutputPath, streamkey, gameNo)
		ImageOutputPath = fmt.Sprintf("%s/%s/%s/1.jpeg",
			videoSnapSetting.OutputPath,
			streamkey,
			gameNo,
		)
		VideoOutputPath = fmt.Sprintf("%s/%s/%s/1.mp4", // Path for the video file
			videoSnapSetting.OutputPath,
			streamkey,
			gameNo,
		)
	}

	// --- Directory Creation ---
	if _, err := os.Stat(outputDir); os.IsNotExist(err) {
		if err := os.MkdirAll(outputDir, 0755); err != nil { // Set permissions to 0755
			utils.ErrorLog(nil, fmt.Sprintf("SnapShootImage: Failed to create directory %s: %v", outputDir, err.Error()))
			return
		}
		utils.InfoLog(fmt.Sprintf("Created directory: %s with permissions 755", outputDir), string(utils.SuccessMessage))
	}

	utils.InfoLog(fmt.Sprintf("Preparing to run FFmpeg for image snap:\n- Input: %s\n- Output: %s", VideoAddr, ImageOutputPath), string(utils.SuccessMessage))

	// Stop previous video snap task (if any, as recorded in Redis)
	taskredisKey := fmt.Sprintf("task:snapshoot:%s", gameNo) // This key typically refers to the *video* task if it's meant to be stopped
	videoSnapTask, err := redis.Get(taskredisKey)
	var videotask VideosnapResponseDTO     // Ensure this DTO is defined elsewhere and imported
	if err == nil && videoSnapTask != "" { // Only try to unmarshal if data was returned and no error
		if err := json.Unmarshal([]byte(videoSnapTask), &videotask); err != nil {
			utils.ErrorLog(nil, fmt.Sprintf("SnapShootImage: Failed to unmarshal previous video task from Redis for key %s: %v", taskredisKey, err))
		}
	} else {
		utils.WarnLog(fmt.Sprintf("SnapShootImage: No previous video snap task found for %s or Redis error: %v", taskredisKey, err), string(utils.SuccessMessage))
	}

	// Kill previous FFmpeg process if it was associated with this gameNo
	if videotask.ProcessId != 0 {
		// utils.InfoLog(fmt.Sprintf("SnapShootImage: Attempting to kill previous video process with PID %d to capture image.", videotask.ProcessId), string(utils.SuccessMessage))
		if err := killFfmpegProcess(videotask.ProcessId, time.Duration(videoSnapSetting.AfterEnd)); err != nil {
			utils.InfoLog(fmt.Sprintf("Failed to kill previous video process with PID %d (possibly already exited or error during kill): %v", videotask.ProcessId, err), string(utils.ErrorMessage))
		} else {
			utils.InfoLog(fmt.Sprintf("Previous video process with PID %d ended for new image snap.", videotask.ProcessId), string(utils.SuccessMessage))
		}
	}

	// --- FFmpeg Command Setup ---
	//seekTimeString := fmt.Sprintf("%d", videoSnapSetting.AfterEnd)
	command := exec.Command("ffmpeg",
		"-i", VideoAddr, // your video/stream URL
		"-frames:v", "1", // extract 1 frame only
		"-vcodec", "mjpeg", // output JPEG image
		"-s", videoSnapSetting.VideoSize, // e.g. 320x240
		"-f", "image2",
		"-vf", videoSnapSetting.ZoomIn,
		"-y", // overwrite output
		"-hide_banner",
		"-loglevel", "error",
		ImageOutputPath,
	)

	// Start the command
	// Capture stdout
	stdoutPipe, _ := command.StdoutPipe()

	// Capture stderr (FFmpeg usually writes logs to stderr)
	stderrPipe, _ := command.StderrPipe()

	// Start the command
	if err := command.Start(); err != nil {
		utils.ErrorLog(fmt.Sprintf("Failed to start FFmpeg: %v", err), string(utils.ErrorMessage))
		return
	}

	// Read stdout
	stdoutBytes, _ := io.ReadAll(stdoutPipe)
	if len(stdoutBytes) > 0 {
		utils.InfoLog(fmt.Sprintf("FFmpeg STDOUT: %s", string(stdoutBytes)), "info")
	}

	// Read stderr
	stderrBytes, _ := io.ReadAll(stderrPipe)
	if len(stderrBytes) > 0 {
		utils.ErrorLog(fmt.Sprintf("FFmpeg STDERR: %s", string(stderrBytes)), "error")
	}

	currentPid := command.Process.Pid
	go func() {
		defer func() {
			processMutex.Lock()
			currentFFmpegProcesses--
			utils.InfoLog(fmt.Sprintf("Decremented total FFmpeg processes to %d after image snap [concurrency: %d].", currentFFmpegProcesses, currentFFmpegProcesses), string(utils.SuccessMessage))
			processMutex.Unlock()
		}()
		// --- Memory Leak Fix (activeFFmpegPids) START ---
		processKey := fmt.Sprintf("%s-%s-snap-%d", gameNo, streamkey, currentPid)
		pidMutex.Lock()
		activeFFmpegPids[processKey] = uint(currentPid)
		pidMutex.Unlock()
		//utils.InfoLog(fmt.Sprintf("Added PID %d to activeFFmpegPids map with key %s", currentPid, processKey), string(utils.SuccessMessage))

		defer func() {
			pidMutex.Lock()
			delete(activeFFmpegPids, processKey)
			pidMutex.Unlock()
			//utils.InfoLog(fmt.Sprintf("Removed PID %d from activeFFmpegPids map with key %s", currentPid, processKey), string(utils.SuccessMessage))
		}()
		done := make(chan error, 1)
		go func() {
			done <- command.Wait()
		}()
		select {
		case err := <-done:
			if err != nil {
				utils.WarnLog(fmt.Sprintf("GameNo : %s | ffmpeg image process (PID: %d) terminated with error: %v", gameNo, currentPid, err), string(utils.ErrorMessage))
				// No explicit kill needed here, command.Wait() means it already terminated.
			} else {
				utils.InfoLog(fmt.Sprintf("GameNo : %s | ffmpeg image process (PID: %d) completed successfully.", gameNo, currentPid), string(utils.SuccessMessage))
			}
		case <-time.After(2000 * time.Millisecond): // Timeout for the image capture (short timeout as it's just a single frame)
			utils.ErrorLog(fmt.Sprintf("GameNo: %s | ffmpeg image process (PID: %d) timed out after 3 seconds. Killing it.", gameNo, currentPid), string(utils.ErrorMessage))

			killFfmpegProcess(uint(videotask.ProcessId), time.Duration(videoSnapSetting.AfterEnd)*time.Second)
		}
		// kill video process to stop records video
		//time.Sleep(time.Duration(videoSnapSetting.AfterEnd) * time.Second)
		killFfmpegProcess(uint(videotask.ProcessId), time.Duration(videoSnapSetting.AfterEnd)*time.Second)
		// --- File Upload ---
		fileupload := []string{
			ImageOutputPath,
			VideoOutputPath, // Include the video file path here
		}
		UploadPrefix := fmt.Sprintf("%s/%s", currentDate, streamkey) // Or based on videoSnapSetting.FileName logic for upload path
		if videoSnapSetting.ServiceAcccount != "" {
			storeconfig.UploadFilesToGCS(videoSnapSetting.BucketName, videoSnapSetting.ServiceAcccount, UploadPrefix, fileupload, videoSnapSetting.DeleteLocalStore)

		}

	}() // End of goroutine
}

// SnapVideo initiates a video recording from a stream using FFmpeg.

func SnapVideo(gameNo string, streamkey string) (processId int, err error) {
	processMutex.Lock()
	if currentFFmpegProcesses >= maxFFmpegProcesses {
		processMutex.Unlock()
		utils.ErrorLog(nil, fmt.Sprintf("SnapVideo: Too many FFmpeg processes running (%d/%d). Cannot start new video task for %s:%s.",
			currentFFmpegProcesses, maxFFmpegProcesses, streamkey, gameNo))
		return 0, fmt.Errorf("system busy: %s", "Too many FFmpeg processes running")
	}
	currentFFmpegProcesses++
	processMutex.Unlock()
	/*
		defer func() {
			processMutex.Lock()
			currentFFmpegProcesses--
			processMutex.Unlock()
			utils.InfoLog(fmt.Sprintf("Decremented total FFmpeg processes to %d after video snap.", currentFFmpegProcesses), string(utils.SuccessMessage))
		}()
	*/
	redisDeskKey := fmt.Sprintf("deskSetting:table:%s", streamkey)
	tableSetting, err := redis.Get(redisDeskKey)
	if err != nil {
		utils.InfoLog(fmt.Sprintf("SnapVideo: [skipped] table no setting config desk key %s: %v ", redisDeskKey, err), string(utils.WarningMessage))
	}

	var tableSnapSetting desks.DeskSettingResponseDTO
	if tableSetting != "" {
		if err := json.Unmarshal([]byte(tableSetting), &tableSnapSetting); err != nil {
			utils.InfoLog(fmt.Sprintf("SnapVideo:  [skipped] No data (failed to unmarshal) from redis for key %s: %v", redisDeskKey, err), string(utils.WarningMessage))
		}
	}

	var Server_ID uint
	if tableSnapSetting.DeskStreamServer != 0 {
		Server_ID = tableSnapSetting.DeskStreamServer
	} else {
		Server_ID = 1
	}

	redisServerKey := fmt.Sprintf("videoSetting:server:%d", Server_ID)
	videoInfo, err := redis.Get(redisServerKey)
	if err != nil {
		return 0, fmt.Errorf("failed to get video settings from Redis for key %s: %v", redisServerKey, err)
	}
	if videoInfo == "" {
		return 0, fmt.Errorf("video settings from Redis for key %s are empty", redisServerKey)
	}

	var videoSnapSetting setting.VideoSnapSettingResponseDTO
	if err := json.Unmarshal([]byte(videoInfo), &videoSnapSetting); err != nil {
		return 0, fmt.Errorf("failed to unmarshal video settings from Redis: %v", err)
	}
	currentDate := time.Now().Format("20060102")

	VideoAddr := fmt.Sprintf("%s%s%s", videoSnapSetting.Rtmp, streamkey, videoSnapSetting.Prefix)

	var outputPath string
	var outputDir string

	if videoSnapSetting.FileName == "no" || videoSnapSetting.FileName == "" {
		outputDir = fmt.Sprintf("%s/%s/%s", videoSnapSetting.OutputPath, currentDate, streamkey)
		outputPath = fmt.Sprintf("%s/%s/%s/%s.mp4",
			videoSnapSetting.OutputPath,
			currentDate,
			streamkey,
			gameNo,
		)
	} else {
		outputDir = fmt.Sprintf("%s/%s/%s", videoSnapSetting.OutputPath, streamkey, gameNo)
		outputPath = fmt.Sprintf("%s/%s/%s/1.mp4",
			videoSnapSetting.OutputPath,
			streamkey,
			gameNo,
		)
	}
	utils.InfoLog(fmt.Sprintf("process using stream server id: %d | GameNo : %s | videoURL : %s", Server_ID, gameNo, VideoAddr), string(utils.SuccessMessage))

	if _, err := os.Stat(outputDir); os.IsNotExist(err) {
		if err := os.MkdirAll(outputDir, 0755); err != nil {
			utils.ErrorLog(nil, fmt.Sprintf("error creating directory %s: %v", outputDir, err.Error()))
			return 0, fmt.Errorf("error creating directory: %v", err.Error())
		}
		utils.InfoLog(fmt.Sprintf("Created directory: %s with permissions 755", outputDir), string(utils.SuccessMessage))
	} else {
		utils.InfoLog(fmt.Sprintf("Directory already exists: %s", outputDir), string(utils.SuccessMessage))
	}

	//	tpadFilter := fmt.Sprintf("tpad=start_duration=%d:stop_duration=%d:color=black", videoSnapSetting.BeforeStart, videoSnapSetting.AfterEnd)
	//totalDuration := videoSnapSetting.Duration + videoSnapSetting.BeforeStart + videoSnapSetting.AfterEnd
	//totalDurationString := fmt.Sprintf("%d", totalDuration)
	command := exec.Command("ffmpeg",
		"-i", VideoAddr,
		"-y",
		"-f", "mp4",
		"-an",
		"-c:v", "libx264",
		"-movflags", "+frag_keyframe+empty_moov+faststart",
		"-preset", videoSnapSetting.VideoType,
		"-s", videoSnapSetting.VideoSize,
		"-t", fmt.Sprintf("%d", videoSnapSetting.Duration),
		"-loglevel", "info",
		"-vf", videoSnapSetting.ZoomIn,
		outputPath,
	)

	var outBuf, errBuf bytes.Buffer
	command.Stdout = &outBuf
	command.Stderr = &errBuf

	if err := command.Start(); err != nil {
		utils.ErrorLog(nil, fmt.Sprintf("GameNo : %s | failed to start ffmpeg process: %v (command.Start error)", gameNo, err.Error()))
		return 0, fmt.Errorf("failed to start FFmpeg process: %v", err)
	}
	pid := command.Process.Pid
	utils.InfoLog(fmt.Sprintf("GameNo : %s | ffmpeg video recording process started with PID: %d", gameNo, pid), string(utils.SuccessMessage))

	go func() {
		defer func() {
			processMutex.Lock()
			currentFFmpegProcesses--
			utils.InfoLog(fmt.Sprintf("Decremented total FFmpeg processes to %d after video snap [concurrency: %d].", currentFFmpegProcesses, currentFFmpegProcesses), string(utils.SuccessMessage))
			processMutex.Unlock()
		}()
		processKey := fmt.Sprintf("%s-%s-video-%d", gameNo, streamkey, pid)

		pidMutex.Lock()
		activeFFmpegPids[processKey] = uint(pid)
		pidMutex.Unlock()
		defer func() {
			pidMutex.Lock()
			delete(activeFFmpegPids, processKey)
			pidMutex.Unlock()
			utils.InfoLog(fmt.Sprintf("Removed PID %d from activeFFmpegPids map with key %s", pid, processKey), string(utils.SuccessMessage))
		}()

		done := make(chan error, 1)
		go func() {
			done <- command.Wait()
		}()

		select {
		case err := <-done:
			stderrOutput := errBuf.String()
			stdoutOutput := outBuf.String()

			if err != nil {
				exitErr, ok := err.(*exec.ExitError)
				if ok {
					if exitErr.Sys() != nil {
						if waitStatus, ok := exitErr.Sys().(syscall.WaitStatus); ok {
							if waitStatus.Signal() == syscall.SIGKILL {
								utils.ErrorLog(nil, fmt.Sprintf("GameNo : %s | ffmpeg video process (PID: %d) was kill by Event Submit Game SIGKILL (kill -9 PID).",
									gameNo, pid))
								return
							} else if waitStatus.Signal() == syscall.SIGINT { // <-- ADDED THIS BLOCK
								utils.InfoLog(fmt.Sprintf("GameNo : %s | ffmpeg video process (PID: %d) was gracefully terminated by SIGINT (likely from killFfmpegProcess).",
									gameNo, pid), string(utils.SuccessMessage))
								return
							}
						}
					}

					streamReadErrors := []string{
						"Input/output error",
						"No data received",
						"Connection reset by peer",
						"Protocol not found",
						"Resource temporarily unavailable",
						"Invalid data found when processing input",
						"Broken pipe",
						"Error reading data",
						"Server returned 404 Not Found",
						"Failed to open segment",
						"Could not find codec parameters",
						"Error while decoding stream",
						"End of file",
						"Undefined error",
						"Input stream #0:0 has no data",
						"Connection refused",
						"Permission denied",
					}
					isStreamReadError := false
					for _, pattern := range streamReadErrors {
						if strings.Contains(stderrOutput, pattern) {
							isStreamReadError = true
							break
						}
					}

					if isStreamReadError {
						utils.ErrorLog(nil, fmt.Sprintf("GameNo : %s | ffmpeg video process (PID: %d) terminated due to video stream read error. Error: %v\nFFmpeg Stdout: %s\nFFmpeg Stderr: %s",
							gameNo, pid, err.Error(), stdoutOutput, stderrOutput))
					} else {
						utils.WarnLog(nil, fmt.Sprintf("GameNo : %s | ffmpeg video process (PID: %d) terminated with a generic error | was kill by Event Submit Game | Error : %v",
							gameNo, pid, err.Error()))
					}

				} else {
					utils.ErrorLog(nil, fmt.Sprintf("GameNo : %s | ffmpeg video process (PID: %d) terminated with non-ExitError: %v\nFFmpeg Stdout: %s\nFFmpeg Stderr: %s",
						gameNo, pid, err.Error(), stdoutOutput, stderrOutput))
				}
			} else {
				utils.InfoLog(fmt.Sprintf("GameNo: %s | ffmpeg video process (PID: %d) completed successfully.\nFFmpeg Stdout: %s", gameNo, pid, stdoutOutput), string(utils.SuccessMessage))
			}

		case <-time.After(time.Duration(videoSnapSetting.Duration+5) * time.Second):
			utils.ErrorLog(nil, fmt.Sprintf("GameNo: %s | ffmpeg video process (PID: %d) timed out after %d seconds. Reason: Likely unable to read video stream or process hung. Killing it.",
				gameNo, pid, videoSnapSetting.Duration))
			killFfmpegProcess(uint(pid), 0)
		}
	}()

	return pid, nil
}
