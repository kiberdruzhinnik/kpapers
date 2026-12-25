use axum::{
    http::StatusCode,
    response::{IntoResponse, Response},
};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum AppError {
    InvalidInput,
    Unauthenticated,
    Forbidden,
    NotFound,
    Conflict,
    Upstream,
    Internal,
}

impl AppError {
    pub(crate) fn internal(operation: &'static str) -> Self {
        crate::logging::service_failed(operation, "internal operation failed");
        Self::Internal
    }

    pub fn status(self) -> StatusCode {
        match self {
            Self::InvalidInput => StatusCode::BAD_REQUEST,
            Self::Unauthenticated => StatusCode::UNAUTHORIZED,
            Self::Forbidden => StatusCode::FORBIDDEN,
            Self::NotFound => StatusCode::NOT_FOUND,
            Self::Conflict => StatusCode::CONFLICT,
            Self::Upstream => StatusCode::BAD_GATEWAY,
            Self::Internal => StatusCode::INTERNAL_SERVER_ERROR,
        }
    }
}

impl IntoResponse for AppError {
    fn into_response(self) -> Response {
        self.status().into_response()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use axum::body::to_bytes;

    #[tokio::test]
    async fn status_errors_keep_empty_response_bodies() {
        for (error, status) in [
            (AppError::InvalidInput, 400),
            (AppError::Unauthenticated, 401),
            (AppError::Forbidden, 403),
            (AppError::NotFound, 404),
            (AppError::Conflict, 409),
            (AppError::Upstream, 502),
            (AppError::Internal, 500),
        ] {
            let response = error.into_response();
            assert_eq!(response.status(), status);
            assert!(to_bytes(response.into_body(), 0).await.unwrap().is_empty());
        }
    }
}
