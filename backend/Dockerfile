# 本番用のイメージ。サーバーでは Go をビルドしない。
# PC でビルドした linux/amd64 の実行ファイル api を、この Dockerfile と同じ階層（tar の直下）に置いて使う。
FROM gcr.io/distroless/static-debian12:nonroot
# Windows で作った tar は実行の権限が付かないので、ここで付ける
COPY --chmod=755 api /api
USER nonroot
ENTRYPOINT ["/api"]
