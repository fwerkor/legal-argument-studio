FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /legalstudio .
FROM alpine:3.22
RUN addgroup -S studio && adduser -S studio -G studio && mkdir /data && chown studio:studio /data
WORKDIR /app
COPY --from=build /legalstudio /usr/local/bin/legalstudio
USER studio
ENV LEGALSTUDIO_DB=/data/studio.db
EXPOSE 8765
VOLUME ["/data"]
ENTRYPOINT ["legalstudio", "-addr", "0.0.0.0:8765"]
