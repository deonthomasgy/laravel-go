//! Chirper API on Laravel for Rust, modeled on Laravel's 2026 framework benchmark.

use std::process::ExitCode;

use laravel::crypt::{Cipher, Encrypter};
use laravel::model::{model, BelongsTo};
use laravel::pagination::Paginator;
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::Application;

#[model]
pub struct Author {
    pub id: i64,
    pub username: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

#[model]
pub struct Chirp {
    pub id: i64,
    pub text: String,
    pub author_id: i64,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub author: BelongsTo<Author>,
}

async fn index() -> laravel::Result<Json<Paginator<Chirp>>> {
    let chirps = Chirp::query()
        .with(Chirp::author)
        .order_by(Chirp::id.desc())
        .paginate(50)
        .await?;

    Ok(Json(chirps))
}

async fn show(Params(id): Params<i64>) -> laravel::Result<Json<Chirp>> {
    let chirp = Chirp::query().with(Chirp::author).find_or_fail(id).await?;

    Ok(Json(chirp))
}

fn main() -> ExitCode {
    Application::configure()
        .with_config(|config, _| {
            config.app.key = Some(Encrypter::generate_key(Cipher::Aes256Cbc));
            config.app.url = "http://127.0.0.1:18000".to_owned();
            config.server.port = 18000;
        })
        .with_routing(|routing, _| {
            routing.routes(|route| {
                route.get("/up", || async { "" });
                route.get("/api/v1/chirps", index);
                route.get("/api/v1/chirps/{id}", show);
            });
        })
        .run()
}
