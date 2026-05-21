from fastapi import FastAPI, UploadFile, File
import ollama

app = FastAPI()
client = ollama.Client(host='http://ollama:11434')

@app.post("/process-media")
async def process_media(image: UploadFile = File(None), audio: UploadFile = File(None)):
    result = {"image_context": [], "voice_text": ""}

    # 1. Vision Analysis using Qwen-VL
    if image:
        image_bytes = await image.read()
        # Call Qwen-VL via Ollama
        response = client.chat(model='qwen-vl', messages=[
            {
                'role': 'user',
                'content': 'Describe this image in detail and list all objects detected.',
                'images': [image_bytes]
            }
        ])
        result["image_context"] = [response['message']['content']]

    # 2. Voice Transcription using Qwen-ASR (or a similar speech model)
    if audio:
        audio_bytes = await audio.read()
        # Call Qwen-ASR (or equivalent)
        # Note: You may need to verify the specific ASR model name in your local Ollama
        response = client.generate(model='qwen-asr', prompt=audio_bytes) 
        result["voice_text"] = response['response']

    return result