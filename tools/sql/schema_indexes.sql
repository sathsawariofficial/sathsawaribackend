-- This branch's indexes, constraints and triggers. Generated, see tools/README.md.



SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';


ALTER TABLE ONLY public.admin_profiles
    ADD CONSTRAINT admin_profiles_pkey PRIMARY KEY (user_id);



ALTER TABLE ONLY public.announcement_requests
    ADD CONSTRAINT announcement_requests_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.app_settings
    ADD CONSTRAINT app_settings_pkey PRIMARY KEY (key);



ALTER TABLE ONLY public.approch_infos
    ADD CONSTRAINT approch_infos_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.broadcast_notification_requests
    ADD CONSTRAINT broadcast_notification_requests_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.chat_group_members
    ADD CONSTRAINT chat_group_members_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.chat_group_shifts
    ADD CONSTRAINT chat_group_shifts_pkey PRIMARY KEY (group_id, shift_id);



ALTER TABLE ONLY public.chat_groups
    ADD CONSTRAINT chat_groups_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.chat_messages
    ADD CONSTRAINT chat_messages_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.chat_poll_options
    ADD CONSTRAINT chat_poll_options_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.chat_poll_templates
    ADD CONSTRAINT chat_poll_templates_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.chat_poll_votes
    ADD CONSTRAINT chat_poll_votes_pkey PRIMARY KEY (poll_id, user_id);



ALTER TABLE ONLY public.chat_polls
    ADD CONSTRAINT chat_polls_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.chat_reads
    ADD CONSTRAINT chat_reads_pkey PRIMARY KEY (group_id, user_id);



ALTER TABLE ONLY public.complaint_messages
    ADD CONSTRAINT complaint_messages_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.complaints
    ADD CONSTRAINT complaints_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_passenger_availabilities
    ADD CONSTRAINT del_passenger_availabilities_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_passenger_availability_locations
    ADD CONSTRAINT del_passenger_availability_locations_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_pick_drop_advertisement_locations
    ADD CONSTRAINT del_pick_drop_advertisement_locations_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_pick_drop_advertisements
    ADD CONSTRAINT del_pick_drop_advertisements_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_rides
    ADD CONSTRAINT del_rides_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_shift_locations
    ADD CONSTRAINT del_shift_locations_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_shift_request_locations
    ADD CONSTRAINT del_shift_request_locations_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_shift_requests
    ADD CONSTRAINT del_shift_requests_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_shifts
    ADD CONSTRAINT del_shifts_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_users
    ADD CONSTRAINT del_users_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_vehicles
    ADD CONSTRAINT del_vehicles_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_verification_requests
    ADD CONSTRAINT del_verification_requests_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.driver_profiles
    ADD CONSTRAINT driver_profiles_pkey PRIMARY KEY (user_id);



ALTER TABLE ONLY public.driver_ratings
    ADD CONSTRAINT driver_ratings_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.notification_requests
    ADD CONSTRAINT notification_requests_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.passenger_availabilities
    ADD CONSTRAINT passenger_availabilities_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.passenger_availability_locations
    ADD CONSTRAINT passenger_availability_locations_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.passenger_profiles
    ADD CONSTRAINT passenger_profiles_pkey PRIMARY KEY (user_id);



ALTER TABLE ONLY public.passenger_ratings
    ADD CONSTRAINT passenger_ratings_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_advertisement_locations
    ADD CONSTRAINT pick_drop_advertisement_locations_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_advertisements
    ADD CONSTRAINT pick_drop_advertisements_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_driver_payments
    ADD CONSTRAINT pick_drop_driver_payments_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_drivers
    ADD CONSTRAINT pick_drop_drivers_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_fee_payments
    ADD CONSTRAINT pick_drop_fee_payments_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_passenger_fees
    ADD CONSTRAINT pick_drop_passenger_fees_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_passengers
    ADD CONSTRAINT pick_drop_passengers_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_services
    ADD CONSTRAINT pick_drop_services_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.pick_drop_vehicles
    ADD CONSTRAINT pick_drop_vehicles_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.place_notification_settings
    ADD CONSTRAINT place_notification_settings_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.ride_bookings
    ADD CONSTRAINT ride_bookings_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.ride_requests
    ADD CONSTRAINT ride_requests_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.ride_searches
    ADD CONSTRAINT ride_searches_pkey PRIMARY KEY (ride_id);



ALTER TABLE ONLY public.ride_templates
    ADD CONSTRAINT ride_templates_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.rides
    ADD CONSTRAINT rides_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_announcements
    ADD CONSTRAINT shift_announcements_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_attendances
    ADD CONSTRAINT shift_attendances_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_join_requests
    ADD CONSTRAINT shift_join_requests_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_locations
    ADD CONSTRAINT shift_locations_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_occurrence_stops
    ADD CONSTRAINT shift_occurrence_stops_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_occurrences
    ADD CONSTRAINT shift_occurrences_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_passengers
    ADD CONSTRAINT shift_passengers_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_request_locations
    ADD CONSTRAINT shift_request_locations_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shift_requests
    ADD CONSTRAINT shift_requests_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.shifts
    ADD CONSTRAINT shifts_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.smsfcms
    ADD CONSTRAINT smsfcms_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.del_vehicles
    ADD CONSTRAINT uni_del_vehicles_vehicle_number UNIQUE (vehicle_number);



ALTER TABLE ONLY public.vehicles
    ADD CONSTRAINT uni_vehicles_vehicle_number UNIQUE (vehicle_number);



ALTER TABLE ONLY public.user_fcms
    ADD CONSTRAINT user_fcms_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.vehicles
    ADD CONSTRAINT vehicles_pkey PRIMARY KEY (id);



ALTER TABLE ONLY public.verification_requests
    ADD CONSTRAINT verification_requests_pkey PRIMARY KEY (id);



CREATE UNIQUE INDEX idx_admin_profiles_username ON public.admin_profiles USING btree (username);



CREATE INDEX idx_audit_logs_action ON public.audit_logs USING btree (action);



CREATE INDEX idx_audit_logs_admin_id ON public.audit_logs USING btree (admin_id);



CREATE INDEX idx_audit_logs_created_at ON public.audit_logs USING btree (created_at);



CREATE INDEX idx_audit_logs_target_id ON public.audit_logs USING btree (target_id);



CREATE INDEX idx_audit_logs_target_type ON public.audit_logs USING btree (target_type);



CREATE INDEX idx_chat_group_members_group_id ON public.chat_group_members USING btree (group_id);



CREATE UNIQUE INDEX idx_chat_group_members_open ON public.chat_group_members USING btree (group_id, user_id) WHERE (status = ANY (ARRAY['pending'::text, 'approved'::text]));



CREATE INDEX idx_chat_group_members_user_id ON public.chat_group_members USING btree (user_id);



CREATE INDEX idx_chat_group_shifts_shift_id ON public.chat_group_shifts USING btree (shift_id);



CREATE INDEX idx_chat_groups_service_id ON public.chat_groups USING btree (service_id);



CREATE UNIQUE INDEX idx_chat_messages_client_id ON public.chat_messages USING btree (group_id, sender_id, client_message_id) WHERE (client_message_id <> ''::text);



CREATE INDEX idx_chat_messages_group_id ON public.chat_messages USING btree (group_id);



CREATE INDEX idx_chat_messages_group_seq ON public.chat_messages USING btree (group_id, seq);



CREATE UNIQUE INDEX idx_chat_messages_seq ON public.chat_messages USING btree (seq);



CREATE INDEX idx_chat_poll_options_poll_id ON public.chat_poll_options USING btree (poll_id);



CREATE INDEX idx_chat_poll_templates_group_id ON public.chat_poll_templates USING btree (group_id);



CREATE INDEX idx_chat_polls_group_id ON public.chat_polls USING btree (group_id);



CREATE INDEX idx_complaint_messages_complaint_id ON public.complaint_messages USING btree (complaint_id);



CREATE INDEX idx_complaints_assigned_to ON public.complaints USING btree (assigned_to);



CREATE INDEX idx_complaints_category ON public.complaints USING btree (category);



CREATE INDEX idx_complaints_created_at ON public.complaints USING btree (created_at);



CREATE INDEX idx_complaints_status ON public.complaints USING btree (status);



CREATE INDEX idx_complaints_user_id ON public.complaints USING btree (user_id);



CREATE INDEX idx_del_passenger_availabilities_passenger_id ON public.del_passenger_availabilities USING btree (passenger_id);



CREATE INDEX idx_del_passenger_availability_locations_passenger_id ON public.del_passenger_availability_locations USING btree (passenger_id);



CREATE INDEX idx_del_pick_drop_advertisement_locations_advertisement_id ON public.del_pick_drop_advertisement_locations USING btree (advertisement_id);



CREATE INDEX idx_del_pick_drop_advertisements_service_id ON public.del_pick_drop_advertisements USING btree (service_id);



CREATE INDEX idx_del_shift_locations_shift_id ON public.del_shift_locations USING btree (shift_id);



CREATE INDEX idx_del_shift_request_locations_shift_request_id ON public.del_shift_request_locations USING btree (shift_request_id);



CREATE INDEX idx_del_shift_requests_passenger_id ON public.del_shift_requests USING btree (passenger_id);



CREATE INDEX idx_del_shifts_service_id ON public.del_shifts USING btree (service_id);



CREATE INDEX idx_driver_ratings_driver_id ON public.driver_ratings USING btree (driver_id);



CREATE UNIQUE INDEX idx_driver_ratings_trip ON public.driver_ratings USING btree (passenger_id, source, trip_id);



CREATE UNIQUE INDEX idx_occurrence_stop ON public.shift_occurrence_stops USING btree (occurrence_id, sequence);



CREATE UNIQUE INDEX idx_passenger_availability_day ON public.passenger_availabilities USING btree (passenger_id, day_of_week);



CREATE INDEX idx_passenger_availability_locations_passenger_id ON public.passenger_availability_locations USING btree (passenger_id);



CREATE INDEX idx_pick_drop_ads_end_loc ON public.pick_drop_advertisements USING gin (end_location public.gin_trgm_ops);



CREATE INDEX idx_pick_drop_ads_route_points ON public.pick_drop_advertisements USING gin (route_points);



CREATE INDEX idx_pick_drop_ads_start_loc ON public.pick_drop_advertisements USING gin (start_location public.gin_trgm_ops);



CREATE INDEX idx_pick_drop_advertisement_locations_advertisement_id ON public.pick_drop_advertisement_locations USING btree (advertisement_id);



CREATE INDEX idx_pick_drop_advertisements_service_id ON public.pick_drop_advertisements USING btree (service_id);



CREATE INDEX idx_pick_drop_driver_payment_paid ON public.pick_drop_driver_payments USING btree (service_id, paid_at);



CREATE INDEX idx_pick_drop_driver_payments_driver_id ON public.pick_drop_driver_payments USING btree (driver_id);



CREATE INDEX idx_pick_drop_drivers_driver_id ON public.pick_drop_drivers USING btree (driver_id);



CREATE UNIQUE INDEX idx_pick_drop_drivers_open ON public.pick_drop_drivers USING btree (driver_id) WHERE (status = ANY (ARRAY['pending'::text, 'approved'::text]));



CREATE INDEX idx_pick_drop_drivers_service_id ON public.pick_drop_drivers USING btree (service_id);



CREATE INDEX idx_pick_drop_drivers_status ON public.pick_drop_drivers USING btree (status);



CREATE INDEX idx_pick_drop_fee_payment_month ON public.pick_drop_fee_payments USING btree (service_id, month);



CREATE INDEX idx_pick_drop_fee_payments_passenger_id ON public.pick_drop_fee_payments USING btree (passenger_id);



CREATE UNIQUE INDEX idx_pick_drop_passenger_fee_month ON public.pick_drop_passenger_fees USING btree (service_id, passenger_id, from_month);



CREATE UNIQUE INDEX idx_pick_drop_passengers_open_per_service ON public.pick_drop_passengers USING btree (passenger_id, service_id) WHERE (status = ANY (ARRAY['pending'::text, 'approved'::text]));



CREATE INDEX idx_pick_drop_passengers_passenger_id ON public.pick_drop_passengers USING btree (passenger_id);



CREATE INDEX idx_pick_drop_passengers_service_id ON public.pick_drop_passengers USING btree (service_id);



CREATE INDEX idx_pick_drop_passengers_status ON public.pick_drop_passengers USING btree (status);



CREATE UNIQUE INDEX idx_pick_drop_services_active_owner ON public.pick_drop_services USING btree (owner_driver_id) WHERE (status = 'active'::text);



CREATE INDEX idx_pick_drop_services_owner_driver_id ON public.pick_drop_services USING btree (owner_driver_id);



CREATE UNIQUE INDEX idx_pick_drop_services_share_code ON public.pick_drop_services USING btree (share_code) WHERE (share_code <> ''::text);



CREATE INDEX idx_pick_drop_services_status ON public.pick_drop_services USING btree (status);



CREATE INDEX idx_pick_drop_vehicles_driver_id ON public.pick_drop_vehicles USING btree (driver_id);



CREATE UNIQUE INDEX idx_pick_drop_vehicles_open ON public.pick_drop_vehicles USING btree (vehicle_id) WHERE (status = ANY (ARRAY['pending'::text, 'approved'::text]));



CREATE INDEX idx_pick_drop_vehicles_service_id ON public.pick_drop_vehicles USING btree (service_id);



CREATE INDEX idx_pick_drop_vehicles_status ON public.pick_drop_vehicles USING btree (status);



CREATE INDEX idx_pick_drop_vehicles_vehicle_id ON public.pick_drop_vehicles USING btree (vehicle_id);



CREATE INDEX idx_place_notification_settings_places ON public.place_notification_settings USING gin (places);



CREATE UNIQUE INDEX idx_place_notification_user ON public.place_notification_settings USING btree (user_type, user_id);



CREATE INDEX idx_rides_route_points ON public.rides USING gin (route_points);



CREATE INDEX idx_search_composite_filter ON public.ride_searches USING btree (is_active, available_seats, start_datetime);



CREATE INDEX idx_search_end_loc ON public.ride_searches USING gin (end_location public.gin_trgm_ops);



CREATE INDEX idx_search_route_points ON public.ride_searches USING gin (route_points);



CREATE INDEX idx_search_start_loc ON public.ride_searches USING gin (start_location public.gin_trgm_ops);



CREATE INDEX idx_shift_announcement_time ON public.shift_announcements USING btree (shift_id, created_at);



CREATE INDEX idx_shift_announcements_author_id ON public.shift_announcements USING btree (author_id);



CREATE INDEX idx_shift_announcements_service_id ON public.shift_announcements USING btree (service_id);



CREATE UNIQUE INDEX idx_shift_attendance_passenger ON public.shift_attendances USING btree (occurrence_id, passenger_id);



CREATE INDEX idx_shift_attendances_passenger_id ON public.shift_attendances USING btree (passenger_id);



CREATE INDEX idx_shift_attendances_shift_id ON public.shift_attendances USING btree (shift_id);



CREATE INDEX idx_shift_join_requests_passenger_id ON public.shift_join_requests USING btree (passenger_id);



CREATE UNIQUE INDEX idx_shift_join_requests_pending ON public.shift_join_requests USING btree (shift_id, passenger_id) WHERE (status = 'pending'::text);



CREATE INDEX idx_shift_join_requests_service_id ON public.shift_join_requests USING btree (service_id);



CREATE INDEX idx_shift_join_requests_shift_id ON public.shift_join_requests USING btree (shift_id);



CREATE INDEX idx_shift_join_requests_status ON public.shift_join_requests USING btree (status);



CREATE INDEX idx_shift_locations_shift_id ON public.shift_locations USING btree (shift_id);



CREATE UNIQUE INDEX idx_shift_occurrence_date ON public.shift_occurrences USING btree (shift_id, occurrence_date);



CREATE INDEX idx_shift_occurrence_stops_shift_id ON public.shift_occurrence_stops USING btree (shift_id);



CREATE INDEX idx_shift_occurrences_driver_id ON public.shift_occurrences USING btree (driver_id);



CREATE UNIQUE INDEX idx_shift_occurrences_in_transit_driver ON public.shift_occurrences USING btree (driver_id) WHERE (status = 'in_transit'::text);



CREATE UNIQUE INDEX idx_shift_occurrences_in_transit_shift ON public.shift_occurrences USING btree (shift_id) WHERE (status = 'in_transit'::text);



CREATE UNIQUE INDEX idx_shift_occurrences_in_transit_vehicle ON public.shift_occurrences USING btree (vehicle_id) WHERE (status = 'in_transit'::text);



CREATE INDEX idx_shift_occurrences_service_id ON public.shift_occurrences USING btree (service_id);



CREATE INDEX idx_shift_occurrences_starts_at ON public.shift_occurrences USING btree (starts_at);



CREATE INDEX idx_shift_occurrences_status ON public.shift_occurrences USING btree (status);



CREATE UNIQUE INDEX idx_shift_passengers_active ON public.shift_passengers USING btree (shift_id, passenger_id) WHERE (status = 'active'::text);



CREATE INDEX idx_shift_passengers_passenger_id ON public.shift_passengers USING btree (passenger_id);



CREATE INDEX idx_shift_passengers_service_id ON public.shift_passengers USING btree (service_id);



CREATE INDEX idx_shift_passengers_shift_id ON public.shift_passengers USING btree (shift_id);



CREATE INDEX idx_shift_passengers_status ON public.shift_passengers USING btree (status);



CREATE INDEX idx_shift_request_locations_shift_request_id ON public.shift_request_locations USING btree (shift_request_id);



CREATE INDEX idx_shift_requests_end_loc ON public.shift_requests USING gin (end_location public.gin_trgm_ops);



CREATE INDEX idx_shift_requests_passenger_id ON public.shift_requests USING btree (passenger_id);



CREATE INDEX idx_shift_requests_route_points ON public.shift_requests USING gin (route_points);



CREATE INDEX idx_shift_requests_service_id ON public.shift_requests USING btree (service_id);



CREATE INDEX idx_shift_requests_start_loc ON public.shift_requests USING gin (start_location public.gin_trgm_ops);



CREATE INDEX idx_shifts_days_of_week ON public.shifts USING gin (days_of_week);



CREATE INDEX idx_shifts_driver_id ON public.shifts USING btree (driver_id);



CREATE INDEX idx_shifts_service_id ON public.shifts USING btree (service_id);



CREATE INDEX idx_shifts_status ON public.shifts USING btree (status);



CREATE INDEX idx_shifts_vehicle_id ON public.shifts USING btree (vehicle_id);



CREATE UNIQUE INDEX idx_user_fcm ON public.user_fcms USING btree (user_id);



CREATE INDEX idx_user_roles_role ON public.user_roles USING btree (role);



CREATE INDEX idx_user_roles_status ON public.user_roles USING btree (status);



CREATE UNIQUE INDEX idx_user_roles_user_role ON public.user_roles USING btree (user_id, role);



CREATE INDEX idx_users_account_type ON public.users USING btree (account_type);



CREATE UNIQUE INDEX idx_users_mobile ON public.users USING btree (mobile);



CREATE INDEX idx_users_parent_id ON public.users USING btree (parent_id);



CREATE INDEX idx_users_status ON public.users USING btree (status);



CREATE UNIQUE INDEX idx_verification_requests_open ON public.verification_requests USING btree (user_id, role, kind) WHERE (status = 'pending'::text);



CREATE INDEX idx_verification_requests_role ON public.verification_requests USING btree (role);



CREATE INDEX idx_verification_requests_status ON public.verification_requests USING btree (status);



CREATE INDEX idx_verification_requests_user_id ON public.verification_requests USING btree (user_id);



CREATE TRIGGER trg_sync_delete_rides AFTER DELETE ON public.rides FOR EACH ROW EXECUTE FUNCTION public.sync_delete_rides_to_search_replica();



CREATE TRIGGER trg_sync_rides AFTER INSERT OR UPDATE ON public.rides FOR EACH ROW EXECUTE FUNCTION public.sync_rides_to_search_replica();



ALTER TABLE ONLY public.ride_templates
    ADD CONSTRAINT fk_ride_templates_vehicle FOREIGN KEY (vehicle_id) REFERENCES public.vehicles(id);




