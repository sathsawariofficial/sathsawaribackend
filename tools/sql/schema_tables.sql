-- This branch's tables, as the server creates them. Generated, see tools/README.md.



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





CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;






CREATE FUNCTION public.sync_delete_rides_to_search_replica() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
            BEGIN
                DELETE FROM ride_searches WHERE ride_id = OLD.id;
                RETURN OLD;
            END;
            $$;



CREATE FUNCTION public.sync_rides_to_search_replica() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
            BEGIN
                IF NEW.is_active = false THEN
                    DELETE FROM ride_searches WHERE ride_id = NEW.id;
                    RETURN NEW;
                END IF;

                INSERT INTO ride_searches (ride_id, start_location, end_location, route_points, start_datetime, available_seats, is_active)
                VALUES (
                    NEW.id,
                    NEW.start_location,
                    NEW.end_location,
                    NEW.route_points,
                    NEW.start_datetime,
                    (NEW.number_of_seats - NEW.seats_taken), -- Compute actual available seats
                    NEW.is_active
                )
                ON CONFLICT (ride_id) DO UPDATE SET
                    start_location = EXCLUDED.start_location,
                    end_location = EXCLUDED.end_location,
                    route_points = EXCLUDED.route_points,
                    start_datetime = EXCLUDED.start_datetime,
                    available_seats = EXCLUDED.available_seats,
                    is_active = EXCLUDED.is_active;
                RETURN NEW;
            END;
            $$;


SET default_tablespace = '';

SET default_table_access_method = heap;


CREATE TABLE public.admin_profiles (
    user_id text NOT NULL,
    username text NOT NULL,
    admin_role text DEFAULT 'super_admin'::text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.announcement_requests (
    id text NOT NULL,
    title text,
    message text,
    type text,
    link text,
    processed boolean,
    scheduled_at timestamp with time zone,
    created_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.app_settings (
    key text NOT NULL,
    value jsonb NOT NULL,
    updated_by text,
    updated_at timestamp with time zone
);



CREATE TABLE public.approch_infos (
    id text NOT NULL,
    name text,
    number text,
    email text,
    message text,
    type text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.audit_logs (
    id text NOT NULL,
    admin_id text NOT NULL,
    action text NOT NULL,
    target_type text,
    target_id text,
    detail text,
    ip text,
    created_at timestamp with time zone
);



CREATE TABLE public.broadcast_notification_requests (
    id text NOT NULL,
    user_type text NOT NULL,
    title text,
    message text,
    notification_type text,
    processed boolean,
    data text,
    scheduled_at timestamp with time zone,
    created_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.chat_group_members (
    id text NOT NULL,
    group_id text NOT NULL,
    user_id text NOT NULL,
    role text NOT NULL,
    status text NOT NULL,
    requested_at timestamp with time zone NOT NULL,
    decided_by text,
    decided_at timestamp with time zone,
    ended_by text,
    ended_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.chat_group_shifts (
    group_id text NOT NULL,
    shift_id text NOT NULL,
    created_by text,
    created_at timestamp with time zone
);



CREATE TABLE public.chat_groups (
    id text NOT NULL,
    service_id text NOT NULL,
    name text NOT NULL,
    description text,
    status text NOT NULL,
    created_by text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.chat_messages (
    id text NOT NULL,
    group_id text NOT NULL,
    sender_id text NOT NULL,
    kind text NOT NULL,
    body text,
    poll_id text,
    data text,
    client_message_id text,
    deleted_by text,
    deleted_at timestamp with time zone,
    created_at timestamp with time zone,
    seq bigint NOT NULL
);



CREATE SEQUENCE public.chat_messages_seq_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;



ALTER SEQUENCE public.chat_messages_seq_seq OWNED BY public.chat_messages.seq;



CREATE TABLE public.chat_poll_options (
    id text NOT NULL,
    poll_id text NOT NULL,
    "position" bigint NOT NULL,
    text text NOT NULL,
    "time" text NOT NULL,
    lat numeric,
    lng numeric
);



CREATE TABLE public.chat_poll_templates (
    id text NOT NULL,
    group_id text NOT NULL,
    name text NOT NULL,
    question text NOT NULL,
    vehicle_id text,
    driver_id text,
    options jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_by text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.chat_poll_votes (
    poll_id text NOT NULL,
    user_id text NOT NULL,
    option_id text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.chat_polls (
    id text NOT NULL,
    group_id text NOT NULL,
    question text NOT NULL,
    vehicle_id text NOT NULL,
    driver_id text,
    status text NOT NULL,
    closes_at timestamp with time zone,
    closed_at timestamp with time zone,
    shift_id text,
    created_by text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.chat_reads (
    group_id text NOT NULL,
    user_id text NOT NULL,
    read_seq bigint NOT NULL,
    updated_at timestamp with time zone
);



CREATE TABLE public.complaint_messages (
    id text NOT NULL,
    complaint_id text NOT NULL,
    kind text NOT NULL,
    author_id text NOT NULL,
    body text NOT NULL,
    created_at timestamp with time zone
);



CREATE TABLE public.complaints (
    id text NOT NULL,
    user_id text NOT NULL,
    role text NOT NULL,
    category text NOT NULL,
    subject text NOT NULL,
    message text NOT NULL,
    ride_id text,
    status text NOT NULL,
    assigned_to text,
    resolved_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.del_passenger_availabilities (
    id text NOT NULL,
    passenger_id text NOT NULL,
    day_of_week bigint,
    is_required boolean,
    deleted_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.del_passenger_availability_locations (
    id text NOT NULL,
    passenger_id text NOT NULL,
    day_of_week bigint,
    sequence bigint,
    location text,
    lat numeric,
    lng numeric,
    "time" text,
    created_at timestamp with time zone
);



CREATE TABLE public.del_pick_drop_advertisement_locations (
    id text NOT NULL,
    advertisement_id text,
    sequence bigint,
    location text,
    lat numeric,
    lng numeric,
    "time" text,
    created_at timestamp with time zone
);



CREATE TABLE public.del_pick_drop_advertisements (
    id text NOT NULL,
    service_id text,
    title text,
    description text,
    fare numeric,
    days_of_week integer[],
    start_time text,
    end_time text,
    start_location text,
    end_location text,
    route_points text[],
    created_by text,
    deleted_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.del_rides (
    id text NOT NULL,
    driver_id text NOT NULL,
    vehicle_id text NOT NULL,
    start_datetime text NOT NULL,
    estimated_end_datetime text NOT NULL,
    number_of_seats bigint NOT NULL,
    seats_taken bigint DEFAULT 0 NOT NULL,
    start_location text NOT NULL,
    end_location text NOT NULL,
    route_points text[],
    fare numeric NOT NULL,
    route_details text NOT NULL,
    is_active boolean NOT NULL,
    parent_ride_id text,
    code text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.del_shift_locations (
    id text NOT NULL,
    shift_id text,
    sequence bigint,
    location text,
    lat numeric,
    lng numeric,
    "time" text,
    created_at timestamp with time zone
);



CREATE TABLE public.del_shift_request_locations (
    id text NOT NULL,
    shift_request_id text,
    sequence bigint,
    location text,
    lat numeric,
    lng numeric,
    "time" text,
    created_at timestamp with time zone
);



CREATE TABLE public.del_shift_requests (
    id text NOT NULL,
    passenger_id text,
    service_id text,
    contact_number text,
    note text,
    days_of_week integer[],
    start_time text,
    end_time text,
    start_location text,
    end_location text,
    route_points text[],
    deleted_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.del_shifts (
    id text NOT NULL,
    service_id text,
    name text,
    driver_id text,
    vehicle_id text,
    days_of_week integer[],
    start_date text,
    end_date text,
    start_time text,
    end_time text,
    seat_capacity bigint,
    occupied_seats bigint,
    status text,
    return_of_shift_id text,
    created_by text,
    deleted_by text,
    deleted_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.del_users (
    id text NOT NULL,
    mobile text,
    name text,
    gender text,
    password text,
    status text,
    roles text,
    account_type text,
    parent_id text,
    deleted_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.del_vehicles (
    id text NOT NULL,
    driver_id text NOT NULL,
    vehicle_number text NOT NULL,
    vehicle_info text NOT NULL,
    status text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.del_verification_requests (
    id text NOT NULL,
    user_id text,
    role text,
    kind text,
    status text,
    message text,
    documents jsonb DEFAULT '[]'::jsonb NOT NULL,
    review_note text,
    reviewed_by text,
    reviewed_at timestamp with time zone,
    deleted_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.driver_devices (
    driver_id text,
    device_id text
);



CREATE TABLE public.driver_profiles (
    user_id text NOT NULL,
    pin text,
    rating text,
    number_of_votes text,
    verified boolean DEFAULT false NOT NULL,
    verified_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.driver_ratings (
    id text NOT NULL,
    driver_id text NOT NULL,
    passenger_id text NOT NULL,
    source text NOT NULL,
    trip_id text NOT NULL,
    shift_id text,
    rating bigint NOT NULL,
    comment text,
    created_at timestamp with time zone
);



CREATE TABLE public.missing_locations (
    device_id text,
    place text,
    user_lat numeric,
    user_lng numeric
);



CREATE TABLE public.notification_requests (
    id text NOT NULL,
    user_id text NOT NULL,
    user_type text NOT NULL,
    title text,
    message text,
    notification_type text,
    data text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.passenger_availabilities (
    id text NOT NULL,
    passenger_id text NOT NULL,
    day_of_week bigint NOT NULL,
    is_required boolean NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.passenger_availability_locations (
    id text NOT NULL,
    passenger_id text NOT NULL,
    day_of_week bigint NOT NULL,
    sequence bigint NOT NULL,
    location text NOT NULL,
    lat numeric,
    lng numeric,
    "time" text NOT NULL,
    created_at timestamp with time zone
);



CREATE TABLE public.passenger_profiles (
    user_id text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.passenger_ratings (
    id text NOT NULL,
    driver_id text,
    ride_id text,
    passenger_mobile_number text NOT NULL,
    created_at timestamp with time zone
);



CREATE TABLE public.pick_drop_advertisement_locations (
    id text NOT NULL,
    advertisement_id text NOT NULL,
    sequence bigint NOT NULL,
    location text NOT NULL,
    lat numeric,
    lng numeric,
    "time" text NOT NULL,
    created_at timestamp with time zone
);



CREATE TABLE public.pick_drop_advertisements (
    id text NOT NULL,
    service_id text NOT NULL,
    title text NOT NULL,
    description text,
    fare numeric DEFAULT 0 NOT NULL,
    days_of_week integer[] NOT NULL,
    start_time text NOT NULL,
    end_time text NOT NULL,
    start_location text NOT NULL,
    end_location text NOT NULL,
    route_points text[],
    created_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.pick_drop_driver_payments (
    id text NOT NULL,
    service_id text NOT NULL,
    driver_id text NOT NULL,
    amount bigint NOT NULL,
    paid_at timestamp with time zone NOT NULL,
    note text,
    recorded_by text NOT NULL,
    acknowledgement text DEFAULT 'pending'::text NOT NULL,
    acknowledged_at timestamp with time zone,
    acknowledgement_note text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT chk_pick_drop_driver_payments_amount CHECK ((amount > 0))
);



CREATE TABLE public.pick_drop_drivers (
    id text NOT NULL,
    service_id text NOT NULL,
    driver_id text NOT NULL,
    join_type text DEFAULT 'driver'::text NOT NULL,
    status text NOT NULL,
    requested_at timestamp with time zone NOT NULL,
    decided_by text,
    decided_at timestamp with time zone,
    ended_by text,
    ended_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.pick_drop_fee_payments (
    id text NOT NULL,
    service_id text NOT NULL,
    month text NOT NULL,
    passenger_id text NOT NULL,
    amount bigint NOT NULL,
    paid_at timestamp with time zone NOT NULL,
    note text,
    status text NOT NULL,
    recorded_by text NOT NULL,
    recorder_role text NOT NULL,
    decided_by text,
    decided_at timestamp with time zone,
    decision_note text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT chk_pick_drop_fee_payments_amount CHECK ((amount > 0))
);



CREATE TABLE public.pick_drop_passenger_fees (
    id text NOT NULL,
    service_id text NOT NULL,
    passenger_id text NOT NULL,
    from_month text NOT NULL,
    amount bigint NOT NULL,
    set_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT chk_pick_drop_passenger_fees_amount CHECK ((amount >= 0))
);



CREATE TABLE public.pick_drop_passengers (
    id text NOT NULL,
    service_id text NOT NULL,
    passenger_id text NOT NULL,
    status text NOT NULL,
    requested_at timestamp with time zone NOT NULL,
    decided_by text,
    decided_at timestamp with time zone,
    ended_by text,
    ended_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.pick_drop_services (
    id text NOT NULL,
    name text NOT NULL,
    description text,
    owner_driver_id text NOT NULL,
    status text NOT NULL,
    share_code text,
    disabled_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.pick_drop_vehicles (
    id text NOT NULL,
    service_id text NOT NULL,
    vehicle_id text NOT NULL,
    driver_id text NOT NULL,
    status text NOT NULL,
    requested_at timestamp with time zone NOT NULL,
    decided_by text,
    decided_at timestamp with time zone,
    ended_by text,
    ended_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.place_notification_settings (
    id text NOT NULL,
    user_type text NOT NULL,
    user_id text NOT NULL,
    fcm text,
    enabled boolean NOT NULL,
    places text[] NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.ride_bookings (
    id text NOT NULL,
    ride_id text NOT NULL,
    booking_id text,
    name text NOT NULL,
    mobile_number text NOT NULL,
    seats bigint NOT NULL,
    reserved boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.ride_requests (
    id text NOT NULL,
    start_datetime text NOT NULL,
    estimated_end_datetime text NOT NULL,
    number_of_seats bigint NOT NULL,
    start_location text NOT NULL,
    end_location text NOT NULL,
    route_details text,
    contact_number text DEFAULT 'N/A'::text NOT NULL,
    is_active boolean NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.ride_searches (
    ride_id text NOT NULL,
    start_location text NOT NULL,
    end_location text NOT NULL,
    route_points text[] NOT NULL,
    start_datetime text NOT NULL,
    available_seats integer NOT NULL,
    is_active boolean NOT NULL
);



CREATE TABLE public.ride_templates (
    id text NOT NULL,
    ride_id text NOT NULL,
    driver_id text NOT NULL,
    vehicle_id text NOT NULL,
    start_datetime text NOT NULL,
    estimated_end_datetime text NOT NULL,
    number_of_seats bigint NOT NULL,
    seats_taken bigint DEFAULT 0 NOT NULL,
    start_location text NOT NULL,
    end_location text NOT NULL,
    fare numeric NOT NULL,
    route_details text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.rides (
    id text NOT NULL,
    driver_id text NOT NULL,
    vehicle_id text NOT NULL,
    start_datetime text NOT NULL,
    estimated_end_datetime text NOT NULL,
    number_of_seats bigint NOT NULL,
    seats_taken bigint DEFAULT 0 NOT NULL,
    start_location text NOT NULL,
    end_location text NOT NULL,
    route_points text[],
    fare numeric NOT NULL,
    route_details text NOT NULL,
    is_active boolean NOT NULL,
    parent_ride_id text,
    code text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.shift_announcements (
    id text NOT NULL,
    shift_id text NOT NULL,
    service_id text NOT NULL,
    author_id text NOT NULL,
    author_role text NOT NULL,
    message text NOT NULL,
    recipients bigint,
    created_at timestamp with time zone
);



CREATE TABLE public.shift_attendances (
    id text NOT NULL,
    occurrence_id text NOT NULL,
    shift_id text NOT NULL,
    passenger_id text NOT NULL,
    occurrence_date text NOT NULL,
    location_sequence bigint,
    location text,
    location_time text,
    status text NOT NULL,
    marked_at timestamp with time zone,
    marked_by text DEFAULT ''::text NOT NULL,
    reminder_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.shift_join_requests (
    id text NOT NULL,
    shift_id text NOT NULL,
    service_id text NOT NULL,
    passenger_id text NOT NULL,
    location_sequence bigint NOT NULL,
    note text,
    status text NOT NULL,
    requested_at timestamp with time zone NOT NULL,
    decided_by text,
    decided_at timestamp with time zone,
    decision_note text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.shift_locations (
    id text NOT NULL,
    shift_id text NOT NULL,
    sequence bigint NOT NULL,
    location text NOT NULL,
    lat numeric,
    lng numeric,
    "time" text NOT NULL,
    created_at timestamp with time zone
);



CREATE TABLE public.shift_occurrence_stops (
    id text NOT NULL,
    occurrence_id text NOT NULL,
    shift_id text NOT NULL,
    sequence bigint NOT NULL,
    location text,
    status text NOT NULL,
    reached_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone
);



CREATE TABLE public.shift_occurrences (
    id text NOT NULL,
    shift_id text NOT NULL,
    service_id text NOT NULL,
    occurrence_date text NOT NULL,
    start_time text NOT NULL,
    end_time text NOT NULL,
    starts_at text NOT NULL,
    ends_at text NOT NULL,
    driver_id text NOT NULL,
    vehicle_id text NOT NULL,
    shift_name text,
    service_name text,
    driver_name text,
    driver_mobile text,
    vehicle_number text,
    route text,
    status text NOT NULL,
    started_at timestamp with time zone,
    completed_at timestamp with time zone,
    auto_completed boolean DEFAULT false NOT NULL,
    reached_sequence bigint DEFAULT 0 NOT NULL,
    driver_reminder_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.shift_passengers (
    id text NOT NULL,
    shift_id text NOT NULL,
    service_id text NOT NULL,
    passenger_id text NOT NULL,
    location_sequence bigint NOT NULL,
    status text NOT NULL,
    added_by text,
    added_at timestamp with time zone NOT NULL,
    removed_by text,
    removed_at timestamp with time zone,
    removal_reason text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.shift_request_locations (
    id text NOT NULL,
    shift_request_id text NOT NULL,
    sequence bigint NOT NULL,
    location text NOT NULL,
    lat numeric,
    lng numeric,
    "time" text NOT NULL,
    created_at timestamp with time zone
);



CREATE TABLE public.shift_requests (
    id text NOT NULL,
    passenger_id text NOT NULL,
    service_id text,
    contact_number text NOT NULL,
    note text,
    days_of_week integer[] NOT NULL,
    start_time text NOT NULL,
    end_time text NOT NULL,
    start_location text NOT NULL,
    end_location text NOT NULL,
    route_points text[],
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.shifts (
    id text NOT NULL,
    service_id text NOT NULL,
    name text,
    driver_id text NOT NULL,
    vehicle_id text NOT NULL,
    days_of_week integer[] NOT NULL,
    start_date text NOT NULL,
    end_date text DEFAULT ''::text NOT NULL,
    start_time text NOT NULL,
    end_time text NOT NULL,
    seat_capacity bigint NOT NULL,
    occupied_seats bigint DEFAULT 0 NOT NULL,
    status text NOT NULL,
    term boolean DEFAULT false NOT NULL,
    ending_notice_for text DEFAULT ''::text NOT NULL,
    return_of_shift_id text DEFAULT ''::text NOT NULL,
    created_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT chk_shifts_occupied_seats CHECK (((occupied_seats >= 0) AND (occupied_seats <= seat_capacity)))
);



CREATE TABLE public.smsfcms (
    id text NOT NULL,
    app text,
    fcm text NOT NULL,
    app_hash text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.user_fcms (
    id text NOT NULL,
    user_id text NOT NULL,
    fcm text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.user_roles (
    id text NOT NULL,
    user_id text NOT NULL,
    role text NOT NULL,
    status text NOT NULL,
    suspended boolean DEFAULT false NOT NULL,
    update_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.users (
    id text NOT NULL,
    mobile text,
    name text NOT NULL,
    gender text,
    password text NOT NULL,
    status text NOT NULL,
    account_type text DEFAULT 'standard'::text NOT NULL,
    parent_id text,
    profile_picture text,
    update_by text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.vehicles (
    id text NOT NULL,
    driver_id text NOT NULL,
    vehicle_number text NOT NULL,
    vehicle_info text NOT NULL,
    status text,
    number_of_seats bigint DEFAULT 0 NOT NULL,
    has_ac boolean DEFAULT false NOT NULL,
    has_heating boolean DEFAULT false NOT NULL,
    picture text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



CREATE TABLE public.verification_requests (
    id text NOT NULL,
    user_id text NOT NULL,
    role text NOT NULL,
    kind text NOT NULL,
    status text NOT NULL,
    message text,
    documents jsonb DEFAULT '[]'::jsonb NOT NULL,
    review_note text,
    reviewed_by text,
    reviewed_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);



ALTER TABLE ONLY public.chat_messages ALTER COLUMN seq SET DEFAULT nextval('public.chat_messages_seq_seq'::regclass);




