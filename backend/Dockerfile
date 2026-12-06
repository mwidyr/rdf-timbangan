FROM golang:1.22-alpine AS build
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download 2>/dev/null || true
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /server ./cmd/api

FROM alpine:3.19
# tzdata: shift boundaries and daily totals are calculated in the plant's local time zone.
RUN apk add --no-cache tzdata
WORKDIR /app
COPY --from=build /server /app/server
EXPOSE 8080
CMD ["/app/server"]
