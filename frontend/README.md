# Frontend - Fake Godbolt

The frontend is a lightweight, responsive browser UI for Fake Godbolt, built to provide an interactive, real-time coding experience.

## Features & UI Layout

The application features a flexible three-pane layout:
1. **Source Editor (Left)**: Write code in your chosen language. Features syntax highlighting and autocompletion.
2. **Assembly / Bytecode Output (Middle)**: Displays the generated assembly or bytecode when you click **Compile**.
3. **Execution Output (Right)**: Displays the standard output (stdout) and standard error (stderr) when you click **Run**.

All text areas are powered by the robust **Monaco Editor** (loaded from a CDN).

### Key Functionality
- **Language Support**: Switch seamlessly between Swift, Kotlin, Java, C, C++, Objective-C, and more.
- **Execution Modes**:
  - **Compile (Purple Button)**: Translates source code to assembly/bytecode (sends `mode: "asm"`).
  - **Run (Green Button)**: Compiles and executes the program (sends `mode: "exec"`).
- **Sharing**: Generate shareable links that capture your exact source code, selected language, and compiler flags. Supports full URL permalinks (`#state=...`) and backend-backed short URLs (`/api/shortlink/{id}`).
- **Assembly Filtering**: Toggle visibility of compiler directives, comments, labels, and metadata to focus on the actual instructions.
- **Hover Mapping**: Hover over a line in the source code to highlight the corresponding instructions in the assembly pane, and vice-versa.
- **Responsive Design**: On mobile or narrow screens, the three-pane layout intelligently collapses into a tabbed interface.

### Keyboard Shortcuts
- `Ctrl+Enter` (or `Cmd+Enter` on Mac): Compile code (Assembly Mode)
- `Ctrl+Shift+Enter` (or `Cmd+Shift+Enter` on Mac): Execute program (Run Mode)

## Local Development

### Running the Frontend
The frontend consists of static files located in the `public/` directory. It requires the backend API to function correctly.

1. **Serve the Static Files**:
   You can use Python's built-in HTTP server:
   ```bash
   cd public
   python3 -m http.server 3000
   ```

2. **Configure API Endpoint**:
   The frontend communicates with the backend via the `/api` route. When serving locally with a simple HTTP server, you will need to either set up a reverse proxy (like Nginx) or manually update the `API_BASE` constant in `public/main.js` to point to your local API gateway (e.g., `http://localhost:8080`).

### Docker Deployment
The frontend includes a Dockerfile that bundles the static assets with an Nginx alpine image. The Nginx server is configured to proxy `/api` automatically.
```bash
docker build -t comp-exe-frontend .
docker run -p 3000:80 comp-exe-frontend
```

For the recommended integrated deployment involving the frontend, backend, and worker, refer to the Compose setup in the `../infra/` directory.

## Configuration
`API_BASE` is hardcoded in `public/main.js` to `/api`. In production, serve the frontend and backend from the same origin or keep the `/api` reverse proxy in place.
