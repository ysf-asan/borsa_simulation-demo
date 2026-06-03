-- AWS RDS / DBeaver: TimescaleDB eklentisi ve hypertable (bu dosyayı elle çalıştırın).
-- Önkoşul: RDS parameter group’ta shared_preload_libraries içinde timescaledb (gerekirse).
-- Uygulama zaten trades_tick tablosunu SetupTables ile oluşturur; hypertable boş veya dolu tabloya uygulanabilir.

CREATE EXTENSION IF NOT EXISTS timescaledb;

-- Hypertable (zaten hypertable ise hata vermez)
SELECT create_hypertable('trades_tick', 'time', if_not_exists => TRUE);

-- İsteğe bağlı: sıkıştırma politikası (örnek, 7 günden eski chunk’lar)
-- SELECT add_compression_policy('trades_tick', INTERVAL '7 days');
