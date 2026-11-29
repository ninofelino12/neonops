#!/usr/bin/env python3
"""
Simple HTTP server for the public/ directory.
Usage: python3 serve.py [port]

This server handles one request at a time and stays alive.
It uses absolute paths so it works from any working directory.
"""
import http.server
import socketserver
import os
import sys

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else int(os.environ.get("PORT", 8080))

# Resolve paths relative to this script's location
SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
PUBLIC_DIR = os.path.join(SCRIPT_DIR, "public")

if not os.path.isdir(PUBLIC_DIR):
    print(f"Error: public/ not found at {PUBLIC_DIR}", file=sys.stderr)
    sys.exit(1)

os.chdir(PUBLIC_DIR)
print(f"Serving {PUBLIC_DIR} on http://localhost:{PORT}")
sys.stdout.flush()

Handler = http.server.SimpleHTTPRequestHandler
Handler.log_message = lambda self, format, *args: None  # quiet mode

with socketserver.TCPServer(("", PORT), Handler) as httpd:
    print(f"Ready at http://localhost:{PORT} (PID {os.getpid()})")
    sys.stdout.flush()
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        print("\nStopped.")
        sys.stdout.flush()
