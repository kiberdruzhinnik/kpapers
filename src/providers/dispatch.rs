use super::{RemotePdf, local_fixtures, mail_cloud, yandex_disk};
use crate::proxy::EffectiveProxy;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Provider {
    Fixture,
    YandexDisk,
    MailCloud,
}

impl Provider {
    pub(super) fn from_key(key: &str) -> Result<Self, &'static str> {
        match key {
            "yandex_disk" => Ok(Self::YandexDisk),
            "mail_cloud" => Ok(Self::MailCloud),
            _ => Err("unsupported provider"),
        }
    }

    pub(crate) fn for_source(key: &str, source_url: &str) -> Result<Self, &'static str> {
        if source_url.starts_with("fixture://") {
            Ok(Self::Fixture)
        } else {
            Self::from_key(key)
        }
    }

    pub(crate) async fn list(
        self,
        source_url: &str,
        proxy: &EffectiveProxy,
    ) -> Result<Vec<RemotePdf>, String> {
        match self {
            Self::Fixture => local_fixtures::list_root_pdfs(source_url).await,
            Self::YandexDisk => yandex_disk::list_root_pdfs(source_url, proxy)
                .await
                .map_err(|error| error.to_string()),
            Self::MailCloud => mail_cloud::list_root_pdfs(source_url, proxy)
                .await
                .map_err(|error| error.to_string()),
        }
    }

    pub(crate) async fn download(
        self,
        file: &RemotePdf,
        maximum: u64,
        proxy: &EffectiveProxy,
    ) -> Result<Vec<u8>, String> {
        match self {
            Self::Fixture => local_fixtures::download(file, maximum).await,
            Self::YandexDisk => yandex_disk::download(file, maximum, proxy)
                .await
                .map_err(|error| error.to_string()),
            Self::MailCloud => mail_cloud::download(file, maximum, proxy)
                .await
                .map_err(|error| error.to_string()),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn selects_provider_using_the_persisted_key_or_fixture_scheme() {
        let url = "https://example.test/source";
        assert_eq!(
            Provider::for_source("mail_cloud", url),
            Ok(Provider::MailCloud)
        );
        assert_eq!(
            Provider::for_source("yandex_disk", url),
            Ok(Provider::YandexDisk)
        );
        assert_eq!(
            Provider::for_source("unknown", url),
            Err("unsupported provider")
        );
        assert_eq!(
            Provider::for_source("unknown", "fixture://local/"),
            Ok(Provider::Fixture)
        );
    }
}
