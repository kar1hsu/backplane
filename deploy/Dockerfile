FROM golang:1.25-alpine AS go-build
WORKDIR /app
RUN apk add --no-cache git ca-certificates
ENV CGO_ENABLED=0 \
    GOPROXY=https://goproxy.cn,direct \
    GOSUMDB=sum.golang.google.cn
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal

FROM go-build AS api-build
COPY services/api ./services/api
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/api ./services/api

FROM node:20-alpine AS frontend
WORKDIR /app/services/admin/web
COPY services/admin/web/package*.json ./
RUN npm ci
COPY services/admin/web/ ./
RUN npm run build

FROM go-build AS admin-build
COPY services/admin/*.go ./services/admin/
COPY services/admin/internal ./services/admin/internal
COPY services/admin/web/*.go ./services/admin/web/
COPY --from=frontend /app/services/admin/web/dist ./services/admin/web/dist
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/admin ./services/admin

FROM go-build AS migrate-build
COPY services/migrate ./services/migrate
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/migrate ./services/migrate

FROM go-build AS worker-build
COPY services/worker ./services/worker
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/worker ./services/worker

FROM go-build AS scheduler-build
COPY services/scheduler ./services/scheduler
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/scheduler ./services/scheduler

FROM alpine:3.19 AS runtime
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY config/config.yaml.example ./config/config.yaml

FROM runtime AS admin
COPY --from=admin-build /out/admin ./admin
COPY services/admin/config/rbac_model.conf ./config/
EXPOSE 8081
CMD ["./admin"]

FROM runtime AS migrate
COPY --from=migrate-build /out/migrate ./migrate
CMD ["./migrate"]

FROM runtime AS worker
COPY --from=worker-build /out/worker ./worker
CMD ["./worker"]

FROM runtime AS scheduler
COPY --from=scheduler-build /out/scheduler ./scheduler
CMD ["./scheduler"]

FROM runtime AS api
COPY --from=api-build /out/api ./api
EXPOSE 8080
CMD ["./api"]
