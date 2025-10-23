
CREATE TABLE IF NOT EXISTS events (
                                      id BIGSERIAL PRIMARY KEY,
                                      title TEXT NOT NULL,
                                      description TEXT,
                                      start_time TIMESTAMP NOT NULL,
                                      end_time TIMESTAMP NOT NULL,
                                      created_at TIMESTAMP NOT NULL DEFAULT now(),
    updated_at TIMESTAMP NOT NULL DEFAULT now()
    );
CREATE TABLE IF NOT EXISTS archived_events (
                                               id BIGSERIAL PRIMARY KEY,
                                               title TEXT NOT NULL,
                                               description TEXT,
                                               start_time TIMESTAMP NOT NULL,
                                               end_time TIMESTAMP NOT NULL,
                                               created_at TIMESTAMP NOT NULL,
                                               updated_at TIMESTAMP NOT NULL,
                                               archived_at TIMESTAMP NOT NULL DEFAULT now()
    );