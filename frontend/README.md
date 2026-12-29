# Bus stop picker

An Angular 22 page that searches bus stops and selects the one the display shows.
It uses [Angular Material](https://material.angular.dev) and is served by nginx in its own image.

| File | What it does |
|---|---|
| `src/app/app.ts`, `app.html` | The page: state and layout |
| `src/app/bus-stops.ts` | Calls the Go API |
| `src/app/password.ts` | Adds the password to every request and notices when it is refused |
| `src/app/app.spec.ts` | Tests |
| `nginx.conf.template` | Checks the password, then passes `/api` on to the Go container |

## Develop

Needs Node 24. Start the Go API in the project folder with `go run .`, then in `frontend`:

```bash
npm install
npm start
```

Open <http://localhost:4200>. It reloads on every save and asks for no password, because it
talks to the API directly. Run the tests with `npm test`.
