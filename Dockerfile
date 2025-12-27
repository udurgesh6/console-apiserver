FROM alpine:latest

# Install ca-certificates for HTTPS requests
RUN apk add --no-cache ca-certificates

# Create a non-root user
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# Copy the pre-built binary
COPY console-apiserver /app/console-apiserver

# Copy files and prompts directories
COPY files /app/files/
COPY prompts /app/prompts/

# Set permissions
RUN chown -R appuser:appgroup /app && \
    chmod +x /app/console-apiserver

EXPOSE 8080

USER appuser

CMD ["./console-apiserver"]
