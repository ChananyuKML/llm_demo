FROM python:3.10-slim
# Install ffmpeg for Whisper audio processing
RUN apt-get update && apt-get install -y ffmpeg libsm6 libxext6
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY qwen_main.py .
CMD ["uvicorn", "qwen_main:app", "--host", "0.0.0.0", "--port", "8000"]