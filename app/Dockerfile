FROM golang:1.23-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o server .

FROM alpine:3.19
RUN apk --no-cache add ca-certificates nodejs npm
RUN addgroup -S appgroup && adduser -S appuser -G appgroup
RUN mkdir -p /app && chown appuser:appgroup /app
COPY --from=build /app/server /server
USER appuser
EXPOSE 8080
ENTRYPOINT ["/server"]
