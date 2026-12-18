# Build from the platform folder: docker build -f services/api/Dockerfile .
FROM golang:1.26 AS build
WORKDIR /src
COPY services/api/go.mod services/api/go.sum services/api/
RUN cd services/api && go mod download
COPY services/api services/api
RUN cd services/api && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
ARG THEME=gotham
COPY --from=build /out/api /app/api
COPY config/event.yaml /app/config/event.yaml
COPY themes/${THEME}/theme.yaml /app/themes/theme.yaml

# The challenge files hold the answers, so they are never baked into an image: mount them at /data/challenges.
ENV HK_LISTEN_ADDR=:8080 \
    HK_EVENT_FILE=/app/config/event.yaml \
    HK_THEME_FILE=/app/themes/theme.yaml \
    HK_CHALLENGES_DIR=/data/challenges/linux
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/app/api"]
