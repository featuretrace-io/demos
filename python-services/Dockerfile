# One Dockerfile for both Python services.
#   docker build --build-arg APP=recommendations python-services
#
# opentelemetry-instrument starts the app with traces, metrics and logs over
# OTLP; the OTEL_* variables in docker-compose.yaml say where to.

FROM python:3.13-slim
WORKDIR /app
ENV PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1
COPY requirements.txt .
RUN pip install --no-cache-dir --disable-pip-version-check -r requirements.txt
COPY *.py ./
ARG APP
RUN test -f "$APP.py"
ENV APP=$APP
USER nobody
EXPOSE 3000
CMD ["sh", "-c", "exec opentelemetry-instrument uvicorn $APP:app --host 0.0.0.0 --port 3000 --no-access-log"]
