# Borsa Simülasyonu

Gerçek zamanlı hisse senedi piyasası simülasyonu. Go backend + HTML/JS frontend.

## Hızlı Başlangıç

```bash
# Paper mod (DB gerektirmez, her şey bellek içi)
go run ./cmd/server

# Tarayıcıdan aç
http://localhost:8080
```

DB olmadan tüm özellikler çalışır: alım/satım, portföy, limit emir, opsiyon, grafik çizimleri, ETF/döviz/maden fiyatları.

## PostgreSQL + AI ile Kullanım

```bash
# 1. .env dosyası oluştur
cp borsa.env.example .env
# .env içine kendi bilgilerini yaz

# 2. Çalıştır
go run ./cmd/server
```

### Bileşenler

| Bileşen | Zorunlu? | Ne işe yarar? |
|---------|----------|---------------|
| PostgreSQL | Hayır | Kullanıcı, portföy, emir geçmişi, mum grafiği kalıcılığı |
| Google Gemini AI | Hayır | Şirket bilançoları (AI üretimli finansal tablolar) + haber havuzu |
| DeepSeek AI | Hayır | Otonom AI yatırımcı botu |
| Finnhub | Hayır | Gerçek XAU/USD, XAG/USD, USDTRY, SPY, QQQ, DIA fiyatları |

### PostgreSQL (opsiyonel)

Herhangi bir PostgreSQL kullanılabilir:

```bash
# Docker ile yerel
docker run -d --name pg -e POSTGRES_PASSWORD=sifre -p 5432:5432 postgres:16
```

`.env` dosyasına yaz:

```
BORSA_DB_HOST=localhost
BORSA_DB_USER=postgres
BORSA_DB_PASS=sifre
BORSA_DB_NAME=postgres
```

### Gemini AI (opsiyonel)

1. [Google AI Studio](https://aistudio.google.com/apikey) → ücretsiz API key oluştur
2. `.env`'ye ekle:

```
BORSA_GEMINI_API_KEY=AIza...
```

### DeepSeek AI (opsiyonel)

```
BORSA_DEEPSEEK_API_KEY=sk-...
```

### Finnhub (opsiyonel)

```
BORSA_FINNHUB_API_KEY=...
```

## API Uç Noktaları

| Yöntem | Path | Açıklama |
|--------|------|----------|
| GET | `/api/instruments` | Hisse kataloğu |
| GET | `/api/company/{SYMBOL}` | Şirket profili + bilanço |
| GET | `/api/portfolio?user_id=1` | Portföy + opsiyon pozisyonları |
| GET | `/api/orderbook?symbol=ANAAIR` | Emir defteri derinliği |
| GET | `/api/candles?symbol=ANAAIR` | 1dk mum grafiği (DB gerekli) |
| GET | `/api/options/chain?symbol=ANAAIR` | Opsiyon zinciri (Black-Scholes) |
| POST | `/api/options/buy` | Opsiyon al |
| POST | `/api/options/sell` | Opsiyon sat |
| GET | `/api/real-assets` | Döviz/maden/ETF fiyatları |
| GET/PUT | `/api/chart-drawings` | Grafik çizimleri |
| GET | `/api/news/recent` | Son haberler |
| WS | `/ws` | Gerçek zamanlı fiyat + işlem akışı |

## Frontend

- **Ana terminal:** `http://localhost:8080/`
- **Şirket sayfası:** `http://localhost:8080/ANAIR`

## Geliştirme

```bash
go test ./... -v
```
