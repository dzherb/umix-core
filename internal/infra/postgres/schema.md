## Diagram

```mermaid
erDiagram

    auth_sessions {
        id uuid PK "not null"
        user_id uuid FK "not null"
        ip_initial inet "not null"
        ip_last inet "not null"
        refresh_token_hash text "not null"
        user_agent text "not null"
        created_at timestamp_with_time_zone "not null"
        last_refresh_at timestamp_with_time_zone "not null"
        updated_at timestamp_with_time_zone "not null"
        revoked_at timestamp_with_time_zone "null"
    }

    goose_db_version {
        id integer PK "not null"
        version_id bigint "not null"
        is_applied boolean "not null"
        tstamp timestamp_without_time_zone "not null"
    }

    media_files {
        id uuid PK "not null"
        user_id uuid FK "not null"
        size_bytes bigint "not null"
        mime_type text "not null"
        status text "not null"
        created_at timestamp_with_time_zone "not null"
        updated_at timestamp_with_time_zone "not null"
    }

    release_pages {
        id uuid PK "not null"
        cover_media_id uuid FK "not null"
        user_id uuid FK "not null"
        artist text "not null"
        slug text "not null"
        title text "not null"
        links text[] "not null"
        created_at timestamp_with_time_zone "not null"
        updated_at timestamp_with_time_zone "not null"
        deleted_at timestamp_with_time_zone "null"
        published_at timestamp_with_time_zone "null"
    }

    users {
        id uuid PK "not null"
        created_at timestamp_with_time_zone "not null"
        updated_at timestamp_with_time_zone "not null"
    }

    media_files ||--o{ release_pages : "release_pages(cover_media_id) -> media_files(id)"
    users ||--o{ auth_sessions : "auth_sessions(user_id) -> users(id)"
    users ||--o{ media_files : "media_files(user_id) -> users(id)"
    users ||--o{ release_pages : "release_pages(user_id) -> users(id)"
```

## Indexes

### `auth_sessions`

- `auth_sessions_pkey`

### `goose_db_version`

- `goose_db_version_pkey`

### `media_files`

- `media_files_pkey`
- `media_files_uploading_id_idx`

### `release_pages`

- `release_cards_user_id_created_at_idx`
- `release_pages_pkey`
- `release_pages_slug_key`

### `users`

- `users_pkey`
