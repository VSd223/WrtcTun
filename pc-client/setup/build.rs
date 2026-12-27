fn main() {
    #[cfg(target_os = "windows")]
    {
        let res = std::path::PathBuf::from(env!("CARGO_MANIFEST_DIR"))
            .join("..")
            .join("assets")
            .join("app.res");
        if res.exists() {
            println!("cargo:rustc-link-arg-bins={}", res.display());
        }
        println!("cargo:rustc-link-arg-bins=/MANIFEST:EMBED");
        println!("cargo:rustc-link-arg-bins=/MANIFESTUAC:level='requireAdministrator' uiAccess='false'");
    }
}
