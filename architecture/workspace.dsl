workspace "Локальный чат с LLM" "Архитектура Go-сервиса с HTTP API, Swagger UI, SQLite и Ollama." {
    !impliedRelationships false

    model {
        user = person "Пользователь" "Ведёт диалоги через Swagger UI или HTTP-клиент."

        chatSystem = softwareSystem "Локальный чат с LLM" "Создаёт диалоги, запрашивает ответы модели и хранит историю." {
            goApi = container "Go API" "Обрабатывает запросы чата и раздаёт Swagger UI. Одна генерация за раз." "Go, net/http" {
                startup = component "Запуск сервера" "Читает параметры окружения, связывает компоненты и запускает HTTP-сервер." "main.go"
                routes = component "Обработчики чатов" "Проверяют запрос, собирают контекст, вызывают модель и сохраняют результат." "http.go"
                swagger = component "Swagger UI" "Показывает OpenAPI и позволяет отправлять запросы из браузера." "swagger.go, OpenAPI 3.0"
                historyStore = component "Доступ к истории" "Создаёт схему, читает диалоги и сохраняет пары вопрос–ответ." "store.go, database/sql"
                modelClient = component "Клиент Ollama" "Формирует запрос к модели, ждёт полный ответ и проверяет результат." "ollama.go, chatModel"
            }

            history = container "История диалогов" "Таблицы chats и turns. База открывается прямо в процессе Go API." "SQLite" "Datastore"
        }

        ollama = softwareSystem "Ollama" "Локальная среда выполнения модели Qwen2.5 0.5B." "External" {
            runtime = container "Сервер Ollama" "Получает контекст и генерирует текст ответа." "Ollama, Qwen2.5 0.5B" "External"
        }

        user -> chatSystem "Общается с моделью и читает историю"
        chatSystem -> ollama "Запрашивает генерацию ответа" "HTTP / JSON"

        user -> goApi "Открывает Swagger UI, отправляет и читает сообщения" "HTTP / JSON, порт 8080"
        goApi -> history "Читает и сохраняет историю" "SQL"
        goApi -> runtime "Запрашивает ответ" "HTTP, порт 11434"
        apiResponse = goApi -> user "Возвращает ответ API" "HTTP / JSON"

        user -> swagger "Открывает документацию и форму Try it out" "HTTP GET /swagger/"
        user -> routes "Создаёт диалоги, отправляет сообщения, читает историю" "HTTP / JSON"
        swagger -> routes "Запускает вызовы API из браузера" "HTTP / JSON"
        startup -> routes "Регистрирует HTTP-обработчики"
        routes -> historyStore "Читает диалог и сохраняет пару"
        routes -> modelClient "Передаёт контекст и получает полный ответ" "chatModel"
        historyStore -> history "Выполняет запросы к chats и turns" "SQL"
        modelClient -> ollama "Запрашивает ответ модели" "HTTP POST /api/chat"
    }

    views {
        systemContext chatSystem "SystemContext" {
            title "C1. Контекст системы"
            include user chatSystem ollama
            autoLayout lr
        }

        container chatSystem "Containers" {
            title "C2. Контейнеры"
            include user goApi history runtime
            exclude apiResponse
            autoLayout lr
            default
        }

        component goApi "Components" {
            title "C3. Компоненты Go API"
            include user startup routes swagger historyStore modelClient history ollama
            autoLayout lr
        }

        dynamic chatSystem "SendMessage" {
            title "Сценарий отправки сообщения"
            user -> goApi "Отправляет POST /api/v1/chats/{id}/messages"
            goApi -> history "Проверяет диалог и читает последние три пары"
            goApi -> runtime "Передаёт контекст в /api/chat и получает полный ответ"
            goApi -> history "Сохраняет вопрос и ответ одним INSERT"
            apiResponse "Возвращает сохранённую пару с HTTP 201"
            autoLayout lr
        }

        styles {
            element "Person" {
                shape Person
                background #123b62
                color #ffffff
            }
            element "Software System" {
                background #184e77
                color #ffffff
            }
            element "Container" {
                background #246592
                color #ffffff
            }
            element "Component" {
                background #d9eaf7
                color #16344a
            }
            element "External" {
                background #556476
                color #ffffff
            }
            element "Datastore" {
                shape Cylinder
            }
            relationship "Relationship" {
                color #4c6073
            }
        }
    }
}
