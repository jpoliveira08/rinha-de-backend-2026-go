FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /server ./cmd/server

FROM gcr.io/distroless/static-debian12
COPY --from=build /server /server
COPY blob.bin /blob.bin
ENV BLOB=/blob.bin
EXPOSE 8080
ENTRYPOINT ["/server"]
