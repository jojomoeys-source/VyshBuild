FROM golang:1.22 AS build
WORKDIR /src
COPY go.mod ./
COPY . .
ARG SERVICE
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/service ./cmd/${SERVICE}

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/service /service
ENTRYPOINT ["/service"]
