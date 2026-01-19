# 1- Video Capture Service

admin-web : admin managemnt
api-service : Service Capture
mysql database

## 2- Deploy

Config/config.yml

# admin-web

     npm run build:prod
     dist
     copy use to deploy in server ( nginx or agine .. )
     Nginx Config required Access API

            http {
            include       mime.types;
            default_type  application/octet-stream;
            sendfile        on;
            keepalive_timeout  65;

            server {
                listen 80;
                location / {
                  root /data/go-video-service/www/dist;
                  index index.html;
                  try_files $uri $uri/ /index.html;
                }
                location /api/account/ {
                        rewrite ^/api/account/(.*)$ /api/$1 break;
                        proxy_pass http://localhost:8000; # service runing port
                        proxy_set_header Host $host;
                        proxy_set_header X-Real-IP $remote_addr;
                        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
                        proxy_set_header X-Forwarded-Proto $scheme;
                }

            }
        }

# api-service

    build api-service to binary file ( golang)
    cd /api-service

    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o api-service.bin .

# Deploy on server

     example deploy to : /opt/video-capture
     service configuration is in config/config.yml
     copy:
      api-service.bin
      config/config.yml

# Run Service as Systemd

    [Unit]
    Description= Go API Service
    After=network.target

    [Service]
    ExecStart=/opt/video-capture/api-service.bin
    WorkingDirectory=/opt/video-capture
    Restart=always
    RestartSec=10
    Environment=TZ=Asia/Phnom_Penh
    User=root
    Group=root
    [Install]
    WantedBy=multi-user.target

# Test

    Open Admin :
    http://localhost
    defualt account :
    username: admin
    password: 123456

Before test make sure the configuration server in admin is ready

# Start Record Video :

      curl --location 'http://localhost:8000/api/videosnap/' \
        --header 'Content-Type: application/x-www-form-urlencoded' \
        --header 'Cookie: csrftoken=UxDMM3UW6x36U63l5l0aJFnDYdmL1ewhSl7i8mAaZ7No1a8X018pJ5dtryK1KpEB' \
        --data-urlencode 'period=11122' \
        --data-urlencode 'qtime=11122' \
        --data-urlencode 'rtmpurl=N01'

# End Vide Record and Capture Image

       curl --location 'http://localhost:8000/api/videostop/' \
        --header 'Content-Type: application/x-www-form-urlencoded' \
        --header 'Cookie: csrftoken=UxDMM3UW6x36U63l5l0aJFnDYdmL1ewhSl7i8mAaZ7No1a8X018pJ5dtryK1KpEB' \
        --data-urlencode 'period=11122' \
        --data-urlencode 'qtime=11122' \
        --data-urlencode 'rtmpurl=N01'
