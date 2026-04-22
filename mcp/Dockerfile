FROM golang:1.23-alpine AS build
WORKDIR /app
COPY . .
RUN go mod tidy && go build -o server .

FROM alpine:3.19
RUN apk --no-cache add ca-certificates docker-cli
COPY --from=build /app/server /server
EXPOSE 3000
ENTRYPOINT ["/server"]
