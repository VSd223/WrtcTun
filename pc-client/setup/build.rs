fn main() {
    println!("cargo:rerun-if-changed=payload/wrtctun-pc.exe.gz");
    println!("cargo:rerun-if-changed=payload/wrtctun-core.exe.gz");
    println!("cargo:rerun-if-changed=payload/wintun.dll.gz");
    #[cfg(target_os = "windows")]
    {
        let res = std::path::PathBuf::from(env!("CARGO_MANIFEST_DIR"))
            .join("..")
            .join("assets")
            .join("app.res");
        if res.exists() {
            println!("cargo:rustc-link-arg-bins={}", res.display());
        }
        println!("cargo:rustc-link-arg-bins=/MANIFEST:NO");
    }
}
