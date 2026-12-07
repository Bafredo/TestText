FROM golang:1.24 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/devsms ./cmd/api

FROM gcr.io/distroless/base-debian12

WORKDIR /app

COPY --from=build /out/devsms /app/devsms
COPY --from=build /src/migrations /app/migrations

EXPOSE 8080

ENTRYPOINT ["/app/devsms"]
