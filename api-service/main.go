package main

import (
	"api-service/config"
	"api-service/utils"
	"fmt"
	"log"
	"net/http"
	"net/http/pprof"

	"time"

	// Import the RabbitMQ package
	auth "api-service/auth"
	roleModel "api-service/lib/roles/models"
	roleRepo "api-service/lib/roles/repository"
	roleService "api-service/lib/roles/services"
	userModel "api-service/lib/users/models"
	"api-service/lib/users/repository"
	userService "api-service/lib/users/services"

	//----
	permissionModel "api-service/lib/permission/model"
	permissionRepo "api-service/lib/permission/repository"
	permissionService "api-service/lib/permission/service"

	// ------
	employeeRepo "api-service/lib/employee"
	employeeService "api-service/lib/employee"

	// ------
	department "api-service/lib/department"

	//--------
	menusService "api-service/lib/menus"
	menusmodel "api-service/lib/menus/model"
	menusRepo "api-service/lib/menus/repository"

	// -------
	videosnap "api-service/lib/videosnap"
	// -------
	videosnapsettings "api-service/lib/videosnap/setting"

	// desk setting
	desksetting "api-service/lib/desks"

	"github.com/rs/cors"
	"github.com/sirupsen/logrus"
	httpSwagger "github.com/swaggo/http-swagger"
	"gorm.io/gorm"

	"api-service/delivery/middleware"
	router "api-service/delivery/routers"

	"github.com/gorilla/mux"
)

var whitelist = map[string]bool{

	"/api/auth/login":                          true,
	"/api/auth/logout":                         true,
	"/api/videosnap/":                          true,
	"/api/videostop/":                          true,
	"/api/videosnap":                           true,
	"/api/videostop":                           true,
	"/api/video/videosnap":                     true,
	"/api/video/videostop":                     true,
	"/api/v1/items/list":                       true,
	"/api/swagger/index.html":                  true,
	"/swagger/index.html":                      true,
	"/swagger/swagger-ui-bundle.js":            true,
	"/swagger/swagger-ui.css":                  true,
	"/swagger/swagger-ui-standalone-preset.js": true,
	"/swagger/doc.json":                        true,
	"/swagger/favicon-32x32.png":               true,
	"/swagger/favicon-16x16.png":               true,
}

func main() {
	loc, err := time.LoadLocation("America/Bogota")
	if err != nil {
		fmt.Println("Error loading location:", err)
		return
	}

	// Get the current time in the specified timezone
	now := time.Now().In(loc)
	fmt.Println("Current time in America/Bogota:", now)

	// Get the UTC time and display it
	utcNow := time.Now().UTC()
	fmt.Println("Current time in UTC:", utcNow)

	// For debugging purposes: compare times
	fmt.Println("Current time in Bogota (as UTC):", now.UTC())
	// Initialize configuration and database
	logger := logrus.New()
	logger.SetFormatter(&logrus.TextFormatter{
		ForceColors: true,
	})
	// Initialize the logger

	cfg, db, err := initConfigAndDatabase("config/config.yml")
	if err != nil {
		logger.Errorf("Initialization error: %v", err)
	}
	err = config.InitRedis(cfg.Redis.Host, cfg.Redis.Port, cfg.Redis.Password)
	if err != nil {
		utils.ErrorLog(err, "Failed to initialize Redis")
		log.Fatalf("Failed to initialize Redis: %v", err)
	}
	utils.InitializeLogger(cfg.Service.LogPtah)
	// Access them via http://localhost:6060/debug/pprof/
	go func() {
		pprofPort := "6060"
		logger.Infof("Pprof server starting on http://localhost:%s/debug/pprof/", pprofPort)
		pprofMux := http.NewServeMux()
		pprofMux.HandleFunc("/debug/pprof/", pprof.Index)
		pprofMux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		pprofMux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		pprofMux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		pprofMux.HandleFunc("/debug/pprof/trace", pprof.Trace)
		pprofMux.Handle("/debug/pprof/heap", pprof.Handler("heap"))
		pprofMux.Handle("/debug/pprof/goroutine", pprof.Handler("goroutine"))
		pprofMux.Handle("/debug/pprof/block", pprof.Handler("block"))
		pprofMux.Handle("/debug/pprof/mutex", pprof.Handler("mutex"))
		pprofMux.Handle("/debug/pprof/threadcreate", pprof.Handler("threadcreate"))
		if err := http.ListenAndServe("localhost:"+pprofPort, pprofMux); err != nil {
			logger.Errorf("Pprof server failed: %v", err)
		}
	}()
	r := mux.NewRouter()
	// Create a new CORS handler with desired options
	corsHandler := cors.New(cors.Options{
		AllowedOrigins:   []string{"http://localhost:8080", "http://localhost:3300", "http://localhost:3000", "http://192.168.50.102:8080", "*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		ExposedHeaders:   []string{"*"},
		AllowCredentials: true,
	})
	handler := corsHandler.Handler(r)

	userRepository := auth.NewUserRepository(db)
	authService := auth.NewAuthService(userRepository)
	userRepo := repository.NewUserRepository(db)
	userService := userService.NewUserService(userRepo)
	userModel.MigrateUsers(db)

	roleRepo_ := roleRepo.NewRoleRepository(db)
	roleService := roleService.NewRoleService(roleRepo_)
	roleModel.MigrateRoles(db)

	permissionRepo_ := permissionRepo.NewPermissionRepository(db)
	permissionModel.MigrateRoleAccesses(db)
	permissionService := permissionService.NewPermissionService(permissionRepo_)

	employeeRepo_ := employeeRepo.NewEmployeeRepository(db)
	employeeService_ := employeeService.NewEmployeeService(employeeRepo_)

	departmentRepo_ := department.NewDepartmentRepository(db)
	deprtmentService := department.NewDepartmentService(departmentRepo_)

	menusRepo_ := menusRepo.NewMenuRepository(db)
	menusmodel.MigrateMenu(db)
	menusService_ := menusService.NewMenuService(menusRepo_)

	videoRepo_ := videosnap.NewVideosnapRepository(db)
	videosnap.MigrateDB(db)
	videosnapService_ := videosnap.NewVideosnapService(videoRepo_)

	videoSettingRepo_ := videosnapsettings.NewVideoSnapSettingRepository(db)
	videosnapsettings.MigrateDB(db)
	videosnapsettingsService_ := videosnapsettings.NewVideoSnapSettingService(videoSettingRepo_)

	desksettingRepo := desksetting.NewDeskSettingRepository(db)
	desksetting.MigrateDB(db)
	desksettingService := desksetting.NewDeskSettingService(desksettingRepo)

	r.Use(middleware.LoggingMiddleware)
	// Wrap the Gorilla mux router with the CORS handler
	r.PathPrefix("/swagger/").Handler(httpSwagger.WrapHandler)
	r.Use(utils.AuthMiddlewareWithWhiteList(whitelist))
	log.Println("      \n                   *       \n.         *        *        *\n.        ***     **=**     ***\n        *\"\"\"*   *|***|*   *\"\"\"*\n       *|***|*  *|*+*|*  *|***|*\n**********\"\"\"*___*//+\\\\*___*\"\"\"*********\n@@@@@@@@@@@@@@@@//   \\\\@@@@@@@@@@@@@@@@@\n###############||ព្រះពុទ្ធ||#################\nTTTTTTTTTTTTTTT||ព្រះធម័||TTTTTTTTTTTTTTTTT\n------------- -//ព្រះសង្ឃ\\\\----------------\n៚ សូមប្រោសប្រទានពរឱ្យប្រតិប័ត្តិការណ៍ប្រព្រឹត្តទៅជាធម្មតា ៚ \n ៚ ជោគជ័យ      ៚សិរីសួរស្តី       ៚សុវត្តិភាព \n_________________________________________\n៚  Application Service is Running Port: " + cfg.Service.Port)

	// Enable Http Handler Direct
	router.SetupAuthRouter(r, authService)
	router.SetupRouter(r, userService)
	router.SetupRoleRouter(r, roleService)
	router.SetupPermissionRouter(r, permissionService)
	router.SetupMenuRouter(r, menusService_)
	router.SetupEmployeeRouter(r, employeeService_)
	router.SetupDepartmentRouter(r, deprtmentService)
	router.SetupVideoSnapRouter(r, videosnapService_)
	router.SetupVideoSnapSettingRouter(r, videosnapsettingsService_)
	router.SetupDeskSettingRouter(r, desksettingService)

	log.Fatal(http.ListenAndServe(":"+cfg.Service.Port, handler))
	select {}
}

func initConfigAndDatabase(configPath string) (config.Config, *gorm.DB, error) {
	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		return cfg, nil, err
	}

	db := config.InitDatabase(configPath)
	return cfg, db, nil
}
