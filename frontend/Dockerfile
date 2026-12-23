FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run build

# nginx with its OpenTelemetry module.
FROM nginx:1.29-alpine-otel
# The settings of nginx.conf.template, with what they are when nobody sets
# them. SERVICE_SUFFIX is for Kubernetes: nginx resolves whole names only.
ENV NGINX_ENTRYPOINT_QUIET_LOGS=1 \
    NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1 \
    OTEL_AGENT_GRPC=featuretrace-agent:4317 \
    STOREFRONT_VERSION=1.0.0 \
    SERVICE_SUFFIX= \
    FEATURETRACE_DASHBOARD_URL=https://dashboard.featuretrace.io
# Only real warnings and errors in the log, not startup chatter.
RUN sed -i -e 's/^error_log\(.*\) notice;/error_log\1 warn;/' \
           -e 's/^worker_processes .*/worker_processes 2;/' \
           -e '1i load_module modules/ngx_otel_module.so;' /etc/nginx/nginx.conf \
 && grep -q '^error_log.* warn;' /etc/nginx/nginx.conf \
 && rm -f /etc/nginx/conf.d/default.conf
COPY shop-proxy.conf /etc/nginx/shop-proxy.conf
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
