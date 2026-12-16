FROM golang:1.24 AS build
WORKDIR /src
COPY . .
ARG VERSION=
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /alertdiet .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /alertdiet /alertdiet
ENTRYPOINT ["/alertdiet"]
