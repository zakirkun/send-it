FROM python:3.12-slim
WORKDIR /app
RUN useradd --system --uid 10001 --no-create-home sendit
COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt
COPY app.py ./
COPY src ./src
USER sendit
EXPOSE 8082
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8082/healthz', timeout=2)" || exit 1
CMD ["uvicorn", "app:app", "--host", "0.0.0.0", "--port", "8082", "--workers", "2"]
