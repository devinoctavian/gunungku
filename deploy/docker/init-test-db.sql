CREATE DATABASE IF NOT EXISTS `gunungku` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE DATABASE IF NOT EXISTS `gunungku_test` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
GRANT ALL PRIVILEGES ON `gunungku`.* TO 'root'@'%';
GRANT ALL PRIVILEGES ON `gunungku_test`.* TO 'root'@'%';
FLUSH PRIVILEGES;
