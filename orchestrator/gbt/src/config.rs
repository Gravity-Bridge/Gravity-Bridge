//! Handles configuration structs + saving and loading for Gravity bridge tools

use crate::args::InitOpts;
use clarity::PrivateKey as EthPrivateKey;
use gravity_utils::types::{GravityBridgeToolsConfig, TomlGravityBridgeToolsConfig};
use std::{
    fs::{self, DirBuilder, OpenOptions},
    io::Write,
    path::{Path, PathBuf},
    process::exit,
};

#[cfg(unix)]
use std::os::unix::fs::{DirBuilderExt, OpenOptionsExt, PermissionsExt};

/// The name of the config file, this file is copied
/// from default-config.toml when generated so that we
/// can include comments
pub const CONFIG_NAME: &str = "config.toml";
/// The name of the keys file, this file is not expected
/// to be hand edited.
pub const KEYS_NAME: &str = "keys.json";
/// The folder name for the config
pub const CONFIG_FOLDER: &str = ".gbt";

/// The keys storage struct, including encrypted and un-encrypted local keys
/// un-encrypted keys provide for orchestrator start and relayer start functions
#[derive(Serialize, Deserialize, Debug, PartialEq, Eq, Default)]
pub struct KeyStorage {
    pub orchestrator_phrase: Option<String>,
    pub ethereum_key: Option<EthPrivateKey>,
}

/// Checks if the user has setup their config environment
pub fn config_exists(home_dir: &Path) -> bool {
    let config_file = home_dir.join(CONFIG_FOLDER).with_file_name(CONFIG_NAME);
    let keys_file = home_dir.join(CONFIG_FOLDER).with_file_name(KEYS_NAME);
    home_dir.exists() && config_file.exists() && keys_file.exists()
}

/// Writes a file containing sensitive key material with owner-only (0600) permissions on Unix.
fn write_secret_file(path: &Path, contents: &str) {
    #[cfg(unix)]
    {
        let mut file = OpenOptions::new()
            .write(true)
            .create(true)
            .truncate(true)
            .mode(0o600)
            .open(path)
            .expect("Unable to open secret file");
        fs::set_permissions(path, fs::Permissions::from_mode(0o600))
            .expect("Unable to set permissions on secret file");
        file.write_all(contents.as_bytes())
            .expect("Unable to write secret file");
    }
    #[cfg(not(unix))]
    {
        fs::write(path, contents).expect("Unable to write secret file");
    }
}

#[cfg(unix)]
fn warn_if_loose_permissions(path: &Path) {
    if let Ok(meta) = fs::metadata(path) {
        let mode = meta.permissions().mode() & 0o777;
        if mode & 0o077 != 0 {
            warn!(
                "Secret file {} has overly permissive mode {:o}; run `chmod 600 {}`",
                path.display(),
                mode,
                path.display()
            );
        }
    }
}

/// Loads a single secret value (such as a private key or mnemonic) from a file, trimming
/// surrounding whitespace. Useful with systemd `LoadCredential` (`$CREDENTIALS_DIRECTORY/...`).
pub fn load_secret_from_file(path: &Path) -> String {
    #[cfg(unix)]
    warn_if_loose_permissions(path);

    fs::read_to_string(path)
        .unwrap_or_else(|e| {
            error!("Failed to read secret file {}: {}", path.display(), e);
            exit(1);
        })
        .trim()
        .to_string()
}

/// Creates the config directory and default config file if it does
/// not already exist
pub fn init_config(_init_ops: InitOpts, home_dir: PathBuf) {
    if home_dir.exists() {
        warn!(
            "The Gravity bridge tools config folder {} already exists!",
            home_dir.to_str().unwrap()
        );
        warn!("You can delete this folder and run init again, you will lose any keys or other config data!");
    } else {
        let mut dir_builder = DirBuilder::new();
        #[cfg(unix)]
        dir_builder.mode(0o700);
        dir_builder
            .create(&home_dir)
            .expect("Failed to create config directory!");

        fs::write(home_dir.join(CONFIG_NAME), get_default_config())
            .expect("Unable to write config file");
        write_secret_file(
            &home_dir.join(KEYS_NAME),
            &toml::to_string(&KeyStorage::default()).unwrap(),
        );
    }
}

/// Loads the default config from the default-config.toml file
/// done at compile time and is included in the binary
/// This is done so that we can have hand edited and annotated
/// config
fn get_default_config() -> String {
    include_str!("default-config.toml").to_string()
}

pub fn get_home_dir(home_arg: Option<PathBuf>) -> PathBuf {
    match (dirs::home_dir(), home_arg) {
        (_, Some(user_home)) => PathBuf::from(&user_home),
        (Some(default_home_dir), None) => default_home_dir.join(CONFIG_FOLDER),
        (None, None) => {
            error!("Failed to automatically determine your home directory, please provide a path to the --home argument!");
            exit(1);
        }
    }
}

/// Load the config file, this operates at runtime
pub fn load_config(home_dir: &Path) -> GravityBridgeToolsConfig {
    let config_file = home_dir.join(CONFIG_FOLDER).with_file_name(CONFIG_NAME);
    if !config_file.exists() {
        return GravityBridgeToolsConfig::default();
    }

    let config =
        fs::read_to_string(config_file).expect("Could not find config file! Run `gbt init`");
    let val: Result<TomlGravityBridgeToolsConfig, _> = toml::from_str(&config);
    match val {
        Ok(v) => v.into(),
        Err(e) => {
            error!("Invalid config! {e:?}");
            exit(1);
        }
    }
}

/// Load the keys file, this operates at runtime
pub fn load_keys(home_dir: &Path) -> KeyStorage {
    let keys_file = home_dir.join(CONFIG_FOLDER).with_file_name(KEYS_NAME);
    if !keys_file.exists() {
        error!(
            "Keys file at {} not detected, use `gbt init` to generate a config.",
            keys_file.to_str().unwrap()
        );
        exit(1);
    }

    #[cfg(unix)]
    warn_if_loose_permissions(&keys_file);

    let keys = fs::read_to_string(keys_file).unwrap();
    match toml::from_str(&keys) {
        Ok(v) => v,
        Err(e) => {
            error!("Invalid keys! {e:?}");
            exit(1);
        }
    }
}

/// Saves the keys file, overwriting the existing one
pub fn save_keys(home_dir: &Path, updated_keys: KeyStorage) {
    let config_file = home_dir.join(CONFIG_FOLDER).with_file_name(KEYS_NAME);
    if !config_file.exists() {
        info!(
            "Config file at {} not detected, using defaults, use `gbt init` to generate a config.",
            config_file.to_str().unwrap()
        );
    }

    write_secret_file(
        &home_dir.join(KEYS_NAME),
        &toml::to_string(&updated_keys).unwrap(),
    );
}

#[cfg(test)]
mod tests {
    use super::*;

    /// Test that the config is both valid toml for the struct and that it's values are
    /// equal to the default values of the config.
    #[test]
    fn test_default_config() {
        // make sure the default config default-config.toml is the same as the default config struct
        let res: TomlGravityBridgeToolsConfig = toml::from_str(&get_default_config()).unwrap();
        let res: GravityBridgeToolsConfig = res.into();
        assert_eq!(res, GravityBridgeToolsConfig::default());
    }

    #[cfg(unix)]
    #[test]
    fn test_secret_file_permissions() {
        let temp_root = std::env::temp_dir().join(format!("gbt_perm_test_{}", std::process::id()));
        let _ = fs::remove_dir_all(&temp_root);

        init_config(InitOpts {}, temp_root.clone());

        let dir_mode = fs::metadata(&temp_root).unwrap().permissions().mode() & 0o777;
        assert_eq!(dir_mode, 0o700, "home dir must be 0700");

        let keys_path = temp_root.join(KEYS_NAME);
        let keys_mode = fs::metadata(&keys_path).unwrap().permissions().mode() & 0o777;
        assert_eq!(keys_mode, 0o600, "keys file must be 0600");

        // Loosen permissions and verify save_keys tightens them back to 0600
        fs::set_permissions(&keys_path, fs::Permissions::from_mode(0o644)).unwrap();
        save_keys(&temp_root, KeyStorage::default());
        let tightened_mode = fs::metadata(&keys_path).unwrap().permissions().mode() & 0o777;
        assert_eq!(tightened_mode, 0o600, "save_keys must enforce 0600");

        // Verify load_secret_from_file trims trailing whitespace/newlines
        let secret_path = temp_root.join("cred_secret");
        write_secret_file(&secret_path, "  test-secret-value\n");
        assert_eq!(load_secret_from_file(&secret_path), "test-secret-value");

        let _ = fs::remove_dir_all(&temp_root);
    }
}
