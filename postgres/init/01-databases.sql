-- One database per service that stores data. Tables are created on startup.
-- inventory-api and payments-api keep their state in memory.
CREATE DATABASE catalog;
CREATE DATABASE orders;
