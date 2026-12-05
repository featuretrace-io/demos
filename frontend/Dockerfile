FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
# Where the UI links to for logs (the FeatureTrace dashboard, as seen from the browser).
ARG VITE_FEATURETRACE_URL=http://localhost:3009
ENV VITE_FEATURETRACE_URL=$VITE_FEATURETRACE_URL
RUN npm run build

FROM nginx:1.29-alpine
# Keep startup chatter out of FeatureTrace: only real warnings and errors.
ENV NGINX_ENTRYPOINT_QUIET_LOGS=1 \
    NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1
RUN sed -i 's/^error_log\(.*\) notice;/error_log\1 warn;/' /etc/nginx/nginx.conf \
 && grep -q '^error_log.* warn;' /etc/nginx/nginx.conf \
 && rm -f /etc/nginx/conf.d/default.conf
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
