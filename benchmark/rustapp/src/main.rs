use std::process::ExitCode;

use laravel::crypt::{Cipher, Encrypter};
use laravel::Application;

fn main() -> ExitCode {
    Application::configure()
        .with_config(|config, _| {
            config.app.key = Some(Encrypter::generate_key(Cipher::Aes256Cbc));
            config.app.url = "http://127.0.0.1:18000".to_owned();
            config.server.port = 18000;
        })
        .with_routing(|routing, _| {
            routing.routes(|route| {
                route.get("/", || async { "Laravel Rust benchmark" });
            });
        })
        .run()
}
