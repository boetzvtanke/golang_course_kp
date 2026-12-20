Запуск:

docker compose up -d --build // cpu режим

или

docker compose -f compose.yaml -f compose.gpu.yaml up -d --build // gpu режим

затем

docker compose exec -T ollama ollama pull qwen2.5:0.5b // первый запуск, скачивание весов qwen

Документация:

Папка architecture - схема проекта в нотации C4, сделанная с помощью Structurizr

API docs/test:

[localhostSwagger](http://localhost:8080/swagger/)

![Пример работы](architecture/example.png)
