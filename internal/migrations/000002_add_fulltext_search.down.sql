-- Удаляем функции
DROP FUNCTION IF EXISTS fuzzy_search_meetings(INTEGER, TEXT);
DROP FUNCTION IF EXISTS search_meetings(INTEGER, TEXT);

-- Удаляем индексы
DROP INDEX IF EXISTS idx_meetings_summary_trgm;
DROP INDEX IF EXISTS idx_meetings_transcription_trgm;
DROP INDEX IF EXISTS idx_meetings_search_vector;

-- Удаляем столбец
ALTER TABLE meetings DROP COLUMN IF EXISTS search_vector;

-- Отключаем расширение (опционально)
-- DROP EXTENSION IF EXISTS pg_trgm;