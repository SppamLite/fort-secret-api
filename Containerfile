FROM docker.io/library/golang:1.27.5 AS build
WORKDIR /src
COPY go.mod main.go config.go main_test.go .env.example ./
ENV CGO_ENABLED=0 GOOS=linux GOARCH=amd64
RUN go test ./... && go build -trimpath -ldflags='-s -w' -o /api .

FROM scratch

COPY --from=build /api /api
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/api"]
