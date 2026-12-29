FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bus-backend .

FROM alpine:3
RUN adduser -D -u 10001 app && install -d -o app /data
COPY --from=build /bus-backend /usr/local/bin/bus-backend
USER app
ENV SELECTION_FILE=/data/selection
EXPOSE 8080
# The app loads every bus stop before it starts listening, so allow it a minute.
HEALTHCHECK --interval=30s --timeout=3s --retries=3 --start-period=60s --start-interval=2s \
	CMD wget -q -O /dev/null http://127.0.0.1:8080/health
CMD ["bus-backend"]
