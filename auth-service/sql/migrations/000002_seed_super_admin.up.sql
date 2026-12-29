INSERT INTO users (email, password_hash, full_name, phone_number, role)
VALUES ('admin@bus.com', '$2a$10$C8suk/Z40qD.wRgHtzjpfORPd/T.yB/cSkLeCXr69ItNWjxmAGuHa', 'Super Admin', '+251911111111', 'ROLE_SUPER_ADMIN')
ON CONFLICT (email) DO NOTHING;
