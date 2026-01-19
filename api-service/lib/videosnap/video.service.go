package videosnap

import (
	redis "api-service/config"
	"api-service/lib/desks"
	"api-service/lib/videosnap/setting"
	"api-service/utils"
	"encoding/json"
	"fmt"
	"net/http"

	"time"

	"github.com/sirupsen/logrus"
)

// VideosnapServiceInterface defines the methods for the VideosnapService
type VideosnapServiceInterface interface {
	VideosnapServiceGetList(requestDto utils.PaginationRequestDTO) utils.ServicePaginationResponse
	VideosnapServiceCreate(createDto VideosnapCreateDTO) (*VideosnapResponseDTO, error)
	VideosnapServiceUpdate(obj []byte) (*VideosnapResponseDTO, error)
	VideosnapServiceGetById(obj []byte) (*VideosnapResponseDTO, error)

	VideosnapServiceDelete(obj []byte) (bool, error)
}
type VideosnapService struct {
	repo *VideosnapRepository
}

func NewVideosnapService(repo *VideosnapRepository) *VideosnapService {
	return &VideosnapService{repo: repo}
}

// VideosnapServiceGetList retrieves a paginated list of videosnaps
func (vs *VideosnapService) VideosnapServiceGetList(requestDto utils.PaginationRequestDTO) utils.ServicePaginationResponse {
	if requestDto.Page <= 0 {
		requestDto.Page = 1 // Default to first page if invalid
	}
	if requestDto.Limit <= 0 {
		requestDto.Limit = 10 // Default limit if invalid
	}
	videosnaps, total, err := vs.repo.GetVideosnapList(int(requestDto.Page), int(requestDto.Limit), requestDto.Query)
	if err != nil {
		utils.ErrorLog(nil, err.Error())                                                                                                                               // Log the error
		return utils.NewServicePaginationResponse(nil, 0, 0, 0, http.StatusInternalServerError, err.Error(), logrus.ErrorLevel, "VideosnapService [GetVideosnapList]") // Return error response
	}
	videosnapDTOs := make([]*VideosnapResponseDTO, len(videosnaps))
	for i, video := range videosnaps {
		videoDTO := &VideosnapResponseDTO{}
		videoDTO.FromModel(video)
		videosnapDTOs[i] = videoDTO
	}
	return utils.NewServicePaginationResponse(videosnapDTOs, total, int(requestDto.Page), int(requestDto.Limit), http.StatusOK, string(utils.SuccessMessage), logrus.InfoLevel, "VideosnapService [GetVideosnapList]")
}

// VideosnapServiceCreate creates a new videosnap
func (vs *VideosnapService) VideosnapServiceCreate(createDto VideosnapCreateDTO) (*VideosnapResponseDTO, error) {
	// check task running // redis store task
	taskredisKey := fmt.Sprintf("task:snapshoot:%s", createDto.GameNo)
	videoSnapTask, err := redis.Get(taskredisKey)
	if err != nil {
		utils.WarnLog("check redis is null, No duplicated data", err.Error())
	}
	var videotask VideosnapResponseDTO
	if err := json.Unmarshal([]byte(videoSnapTask), &videotask); err != nil {
		utils.WarnLog("No current gameNo ffmpeg process", err.Error())
	}
	if videotask.ID > 0 {
		pidToKill := uint(videotask.ProcessId) // Capture the value for the goroutine
		go func(pid uint) {
			defer func() {
				if r := recover(); r != nil {
					utils.ErrorLog(fmt.Errorf("panic in killFfmpegProcess goroutine: %v", r), "Goroutine panicked")
				}
			}()
			killFfmpegProcess(pid, 0)
		}(pidToKill)
	}
	// get server setting
	redisDeskKey := fmt.Sprintf("deskSetting:table:%s", createDto.Streamkey)
	tableSetting, err := redis.Get(redisDeskKey)
	if err != nil {
		utils.WarnLog("table not config in table setting", string(utils.SuccessMessage))
	}
	var tableSnapSetting desks.DeskSettingResponseDTO
	if err := json.Unmarshal([]byte(tableSetting), &tableSnapSetting); err != nil {
		utils.WarnLog("redis key not found", string(utils.SuccessMessage))
	}
	//utils.InfoLog(tableSnapSetting, string(utils.SuccessMessage))
	var Server_ID uint // Change to appropriate type if necessary
	if tableSnapSetting.DeskStreamServer != 0 {
		Server_ID = tableSnapSetting.DeskStreamServer
	} else {
		utils.WarnLog("Using Default Server ID =1 ", string(utils.SuccessMessage))
		Server_ID = 1 // Default Server ID if StreamServer.ID is not set
	}
	//utils.InfoLog(Server_ID, string(utils.SuccessMessage))
	redisServerKey := fmt.Sprintf("videoSetting:server:%d", Server_ID)
	videoInfo, err := redis.Get(redisServerKey)
	if err != nil {
		utils.ErrorLog(err.Error(), " Field Get Data from Redis videoSetting:server:%d")
	}
	//utils.InfoLog(fmt.Sprintf("videoSetting:server:%d", Server_ID), string(utils.SuccessMessage))
	var videoSnapSetting setting.VideoSnapSettingResponseDTO
	if err := json.Unmarshal([]byte(videoInfo), &videoSnapSetting); err != nil {
		utils.ErrorLog(fmt.Errorf("failed to unmarshal value from Redis: %v", err), err.Error())
	}
	//utils.InfoLog(videoSnapSetting, string(utils.SuccessMessage))
	processId, err := SnapVideo(createDto.GameNo, createDto.Streamkey)
	if err != nil {
		utils.ErrorLog(err.Error(), "failed to start video snap")
		return nil, fmt.Errorf("failed to start video snap: %v", err)
	}
	createDto.ProcessId = uint(processId)
	createDto.Rtmp = videoSnapSetting.Rtmp
	createDto.StorePath = videoSnapSetting.OutputPath
	currentDate := time.Now().Format("20060102")

	VideoLink := fmt.Sprintf("%s/%s/%s/%s.mp4",
		videoSnapSetting.AcceessDomain,
		currentDate,
		createDto.Streamkey,
		createDto.GameNo,
	)
	ImageLink := fmt.Sprintf("%s/%s/%s/%s.jpeg",
		videoSnapSetting.AcceessDomain,
		currentDate,
		createDto.Streamkey,
		createDto.GameNo,
	)
	createDto.ImageURL = ImageLink
	createDto.VideoURL = VideoLink
	// Create the videosnap in the repository
	if videotask.ID > 0 {
		createDto.ID = videotask.ID
	}
	createdVideosnap, err := vs.repo.CreateVideosnap(createDto)
	if err != nil {
		utils.ErrorLog(nil, err.Error())
		return nil, fmt.Errorf("%v", err)
	}

	// Task save redis
	redisKey := fmt.Sprintf("task:snapshoot:%s", createdVideosnap.GameNo)
	expiration := time.Minute * 10 // 1 nimutes
	// Store in Redis without expiration
	if err := redis.SetWithExpiration(redisKey, createdVideosnap, expiration); err != nil {
		utils.ErrorLog(nil, err.Error())
		return nil, fmt.Errorf("failed to store task:snapshoot in Redis: %v", err)
	}
	utils.InfoLog(createdVideosnap, "new video task")
	// Create the response DTO
	videosnapDTO := &VideosnapResponseDTO{}
	videosnapDTO.FromModel(createdVideosnap)

	//utils.InfoLog(videosnapDTO, string(utils.SuccessMessage))
	return videosnapDTO, nil
}

// VideosnapServiceUpdate updates an existing videosnap
func (vs *VideosnapService) VideosnapServiceUpdate(obj []byte) (*VideosnapResponseDTO, error) {
	var updateVideosnapRequest VideosnapUpdateDTO
	if err := json.Unmarshal(obj, &updateVideosnapRequest); err != nil {
		utils.ErrorLog(nil, err.Error())
		return nil, fmt.Errorf("%v", err)
	}
	videosnap, err := vs.repo.GetVideosnapByGameNo(*updateVideosnapRequest.GameNo)
	if err != nil {
		utils.LoggerRepository(updateVideosnapRequest.GameNo, "GetVideosnapByGameNo")
		return nil, fmt.Errorf("failed to retrieve videosnap: %v", err)
	}
	// append DATA
	status := true
	updateVideosnapRequest.Status = &status
	SnapShootImage(videosnap.GameNo, videosnap.Streamkey)
	updatedVideosnap, err := vs.repo.UpdateVideosnap(videosnap.ID, updateVideosnapRequest)
	if err != nil {
		utils.ErrorLog(nil, err.Error())
		return nil, fmt.Errorf("%v", err)
	}

	updatedDto := &VideosnapResponseDTO{}
	updatedDto.FromModel(updatedVideosnap)
	//utils.InfoLog(updatedDto, string(utils.SuccessMessage))
	return updatedDto, nil
}

// VideosnapServiceGetById retrieves a videosnap by ID
func (vs *VideosnapService) VideosnapServiceGetById(obj []byte) (*VideosnapResponseDTO, error) {
	var videosnapDTO VideosnapUpdateDTO
	if err := json.Unmarshal(obj, &videosnapDTO); err != nil {
		utils.ErrorLog(nil, err.Error())
		return nil, fmt.Errorf("%v", err)
	}
	videosnap, err := vs.repo.GetVideosnapByID(videosnapDTO.ID)
	if err != nil {
		utils.ErrorLog(nil, err.Error())
		return nil, fmt.Errorf("%v", err)
	}
	resultDto := &VideosnapResponseDTO{}
	resultDto.FromModel(videosnap)
	utils.InfoLog(resultDto, string(utils.SuccessMessage))
	return resultDto, nil
}

// VideosnapServiceDelete deletes a videosnap by ID
func (vs *VideosnapService) VideosnapServiceDelete(obj []byte) (bool, error) {
	var videosnapDTO VideosnapResponseDTO
	if err := json.Unmarshal(obj, &videosnapDTO); err != nil {
		utils.ErrorLog(nil, err.Error())
		return false, fmt.Errorf("%v", err)
	}
	success, err := vs.repo.DeleteVideosnapByID(videosnapDTO.ID)
	if err != nil {
		utils.ErrorLog(nil, err.Error())
		return false, fmt.Errorf("%v", err)
	}

	utils.InfoLog(videosnapDTO, string(utils.SuccessMessage))
	return success, nil
}
