-- name: AddUser
INSERT INTO users (email, bio) VALUES (:email, :bio);

-- name: GetUser
SELECT id, email, bio FROM users WHERE id = :id;

-- name: ByEmail
SELECT id, email, bio FROM users WHERE email = :email;
