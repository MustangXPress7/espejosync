# Contribuir a EspejoSync



Gracias por el interés en EspejoSync.



## Estado del proyecto



El proyecto está en **beta** (`beta 0.2.0`). La prioridad actual es estabilizar el modelo de custodia y el flujo real de sincronización.



## Antes de abrir un issue



- Revisa [README.md](README.md) y [docs/API.md](docs/API.md).

- Incluye versión, sistema operativo, pasos de reproducción, logs relevantes y si el caso fue en LAN, Tailcat u otro modo.

- Para vulnerabilidades de seguridad, usa [SECURITY.md](SECURITY.md) (no abras un issue público).



## Pull requests



Antes de empezar un cambio grande, abre un issue o una discusión con el mantenedor para alinearlo con el modelo del producto.



Referencias normativas para cambios de producto/ingeniería:



- [PRODUCT.md](PRODUCT.md) — modelo y alcance.

- [INVARIANTS.md](INVARIANTS.md) — reglas no negociables.

- [docs/internal/DELETE.md](docs/internal/DELETE.md) — poda/superficie que no debe volver a entrar.



Reglas prácticas:



- cambios pequeños y enfocados;

- tests cuando aplique (`go test ./...`, `npm test`, E2E cuando toque flujo real);

- no introducir superficie nueva sin justificar qué reemplaza o qué simplifica;

- mensajes y UI en español; código/logs/comentarios técnicos en inglés.



## Desarrollo local



```bash

go build -o espejosync.exe .

npm run build      # solo si tocas web/static

go test ./...

npm test

```



También puedes usar `.\iniciar.bat` / `.\iniciar.ps1` para una prueba local aislada.

