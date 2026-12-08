# One Dockerfile for every app of the Nest monorepo.
# The build context is the workspace root, so the image can compile against
# the JavaScript SDK in sdk-nodejs.
#   docker build -f feature-trace-demo/backend/Dockerfile --build-arg APP=catalog-api .

FROM node:22-alpine AS build
WORKDIR /src
COPY sdk-nodejs ./sdk-nodejs
COPY feature-trace-demo/backend/package.json feature-trace-demo/backend/package-lock.json ./feature-trace-demo/backend/
WORKDIR /src/feature-trace-demo/backend
RUN npm ci --no-audit --no-fund
COPY feature-trace-demo/backend/ ./
ARG APP
RUN test -n "$APP" && npx nest build "$APP"

FROM node:22-alpine
ENV NODE_ENV=production
WORKDIR /app
COPY feature-trace-demo/backend/package.json feature-trace-demo/backend/package-lock.json ./
RUN npm ci --omit=dev --no-audit --no-fund && npm cache clean --force
ARG APP
COPY --from=build /src/feature-trace-demo/backend/dist/apps/${APP}/main.js ./main.js
USER node
EXPOSE 3000
CMD ["node", "main.js"]
