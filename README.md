# Weather API Wrapper Service

A Go-based weather API that fetches and returns weather data from a 3rd party provider with Redis caching.

**Project URL:** https://roadmap.sh/projects/weather-api-wrapper-service

## Overview

This project is a weather API wrapper service that demonstrates:
- Working with 3rd party APIs (Visual Crossing Weather API)
- Redis caching with automatic expiration (12-hour TTL)
- Environment variable configuration
- Rate limiting to prevent API abuse
- Layered architecture with proper separation of concerns

## Architecture

```
cmd/
└── weather-api/
    └── main.go           # Application entry point & dependency wiring

internal/
├── api/
│   ├── handlers/         # HTTP request handlers
│   └── routes/           # Route definitions
├── cache/                # Redis cache implementation
├── config/               # Configuration structs
├── models/               # Data structures
└── services/             # Business logic

tests/
├── integration/          # Whole service with in-process Redis and a fake provider
└── unit/                 # Service and configuration tests
```

## Features

- **Weather Data Retrieval**: Get weather forecasts by country and city
- **Redis Caching**: Responses are cached for 12 hours to reduce API calls. If Redis is down, data is requested from the provider directly
- **Rate Limiting**: 100 requests per 10 seconds per IP/endpoint
- **Configurable Days**: Request 1-15 days of weather data via query parameter

## Prerequisites

- Go 1.24+
- Redis server running locally (or Docker, see below)
- Visual Crossing API key ([Get free API key](https://www.visualcrossing.com/weather-api))

## Installation

1. Clone the repository:
```bash
git clone https://github.com/Yer01/weather-app.git
cd weather-app
```

2. Create a `.env` file from the example:
```bash
cp .env.example .env
```

3. Add your Visual Crossing API key to `.env`:
```
API_KEY=your_api_key_here
```

4. Make sure Redis is running on default port (6379)

5. Run the application:
```bash
go run ./cmd/weather-api
```

### Run with Docker

Starts the API together with Redis, only the `.env` file from steps 2-3 is needed:
```bash
docker compose up --build
```

## Configuration

Settings are read from environment variables or from the `.env` file:

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `API_KEY` | Yes | - | Visual Crossing API key |
| `SERVER_HOST` | No | `localhost` | Host the server listens on |
| `SERVER_PORT` | No | `8081` | Port the server listens on |
| `REDIS_ADDR` | No | `localhost:6379` | Redis address |
| `WEATHER_API_URL` | No | Visual Crossing timeline URL | Provider base URL |

## API Usage

### Get Weather Report

```
GET /report/{country}/{city}?days={number}
```

**Parameters:**
| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| country | path | Yes | Country name |
| city | path | Yes | City name |
| days | query | No | Number of days (1-15), default: 7 |

Values are in metric units: temperature in °C, wind speed in km/h, pressure in mbar.

**Example Request:**
```bash
curl "http://localhost:8081/report/Kazakhstan/Almaty?days=3"
```

**Example Response:**
```json
{
  "address": "Almaty,Kazakhstan",
  "resolvedAddress": "Almaty, Kazakhstan",
  "timezone": "Asia/Almaty",
  "tzoffset": 5,
  "days": [
    {
      "datetime": "2026-01-15",
      "temp": -5.2,
      "humidity": 78.5,
      "windspeed": 12.3,
      "pressure": 1015.2,
      "cloudcover": 45.0,
      "sunrise": "08:23:00",
      "sunset": "18:05:00"
    }
  ],
  "stations": {}
}
```

`address` repeats the request, `resolvedAddress` is the place the provider matched it to. For an unknown city the provider can return the weather of another place instead of an error, so check `resolvedAddress`.

**Errors** are returned as plain text:

| Status | Reason |
|--------|--------|
| 400 | Invalid `days`, city or country |
| 404 | The provider rejected this location |
| 429 | Rate limit exceeded |
| 502 | The weather provider is unavailable or rejected the request |

### Health Check

```
GET /health
```

Returns `200` while the server is running. `cache` is `unavailable` when Redis can't be reached:
```json
{"status": "ok", "cache": "ok"}
```

## Development

```bash
make run    # start the server
make test   # run all tests, neither Redis nor an API key is needed
make lint   # gofmt and go vet
make build  # build bin/weather-api
```

## Tech Stack

- **Language**: Go 1.24
- **Router**: [chi](https://github.com/go-chi/chi)
- **Rate Limiting**: [httprate](https://github.com/go-chi/httprate)
- **Cache**: [Redis](https://redis.io/) via [go-redis](https://github.com/redis/go-redis)
- **Weather API**: [Visual Crossing](https://www.visualcrossing.com/weather-api)

## License

MIT
