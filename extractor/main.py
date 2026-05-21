from fastapi import FastAPI, UploadFile, File
from ultralytics import YOLO
import whisper
import shutil
import os

app = FastAPI()

# Load models into memory ONCE when the server boots
print("Loading YOLO and Whisper models...")
yolo_model = YOLO('yolov8n.pt') # 'n' is the nano version: incredibly fast
whisper_model = whisper.load_model("base")
print("Models loaded successfully!")

@app.post("/process-media")
async def process_media(image: UploadFile = File(None), audio: UploadFile = File(None)):
    result_context = {"image_context": [], "voice_text": ""}

    if image:
        img_path = f"temp_{image.filename}"
        with open(img_path, "wb") as buffer:
            shutil.copyfileobj(image.file, buffer)
        
        results = yolo_model(img_path)
        detected_items = []
        for r in results:
            for box in r.boxes:
                class_name = yolo_model.names[int(box.cls)]
                detected_items.append(class_name)
        
                result_context["image_context"] = list(set(detected_items))
        os.remove(img_path)

    if audio:
        audio_path = f"temp_{audio.filename}"
        with open(audio_path, "wb") as buffer:
            shutil.copyfileobj(audio.file, buffer)
        
        transcription = whisper_model.transcribe(audio_path)
        result_context["voice_text"] = transcription["text"].strip()
        os.remove(audio_path) # Clean up

    return result_context