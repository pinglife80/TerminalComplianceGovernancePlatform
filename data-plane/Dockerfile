FROM golang:1.22 AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/dataplane ./cmd/dataplane

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/dataplane /dataplane
EXPOSE 8081
ENTRYPOINT ["/dataplane"]
