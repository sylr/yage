# vi: ft=Dockerfile:

# Built by GoReleaser (dockers_v2): the build context holds the binaries it
# already built, under <os>/<arch>[/<variant>]/yage.
FROM scratch

ARG TARGETPLATFORM

WORKDIR /usr/local/bin

COPY $TARGETPLATFORM/yage yage

CMD ["/usr/local/bin/yage"]
