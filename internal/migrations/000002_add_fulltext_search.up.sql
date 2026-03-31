-- Добавляем полнотекстовый поиск для русских текстов
-- Создаем расширение для полнотекстового поиска
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Добавляем столбец для полнотекстового поиска
ALTER TABLE meetings ADD COLUMN IF NOT EXISTS search_vector tsvector
GENERATED ALWAYS AS (
    setweight(to_tsvector('russian', coalesce(transcription, '')), 'A') ||
    setweight(to_tsvector('russian', coalesce(summary, '')), 'B')
) STORED;

-- Создаем GIN индекс для быстрого поиска
CREATE INDEX IF NOT EXISTS idx_meetings_search_vector ON meetings USING GIN(search_vector);

-- Создаем триграмный индекс для нечеткого поиска
CREATE INDEX IF NOT EXISTS idx_meetings_transcription_trgm ON meetings USING GIN(transcription gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_meetings_summary_trgm ON meetings USING GIN(summary gin_trgm_ops);

-- Функция для поиска встреч с ранжированием
CREATE OR REPLACE FUNCTION search_meetings(
    p_user_id INTEGER,
    p_search_query TEXT
)
RETURNS TABLE(
    id INTEGER,
    transcription TEXT,
    summary TEXT,
    created_at TIMESTAMP,
    rank REAL
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        m.id,
        m.transcription,
        m.summary,
        m.created_at,
        ts_rank(m.search_vector, plainto_tsquery('russian', p_search_query)) as rank
    FROM meetings m
    WHERE m.user_id = p_user_id
        AND m.search_vector @@ plainto_tsquery('russian', p_search_query)
    ORDER BY rank DESC;
END;
$$ LANGUAGE plpgsql;

-- Функция для нечеткого поиска (если полнотекстовый не нашел результатов)
CREATE OR REPLACE FUNCTION fuzzy_search_meetings(
    p_user_id INTEGER,
    p_search_query TEXT
)
RETURNS TABLE(
    id INTEGER,
    transcription TEXT,
    summary TEXT,
    created_at TIMESTAMP,
    similarity REAL
) AS $$
BEGIN
    RETURN QUERY
    SELECT 
        m.id,
        m.transcription,
        m.summary,
        m.created_at,
        GREATEST(
            similarity(m.transcription, p_search_query),
            similarity(m.summary, p_search_query)
        ) as similarity
    FROM meetings m
    WHERE m.user_id = p_user_id
        AND (m.transcription % p_search_query OR m.summary % p_search_query)
    ORDER BY similarity DESC
    LIMIT 20;
END;
$$ LANGUAGE plpgsql;