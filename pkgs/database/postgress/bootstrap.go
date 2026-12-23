package postgress

import (
	"fmt"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"time"

	"github.com/lib/pq"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func NewPortgress() (db *gorm.DB, err error) {
	postgressConf := configuration.ConfigurationData.Database.Postgres

	dsn := fmt.Sprintf(
		"host=%v user=%v password=%v dbname=%v port=%v sslmode=disable",
		postgressConf.Host,
		postgressConf.User,
		postgressConf.Password,
		postgressConf.Name,
		postgressConf.Port,
	)

	fmt.Println("Configuration", dsn)

	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		panic("failed to connect to database: " + err.Error())
	}

	// Get underlying sql.DB for pool config (VERY IMPORTANT in v2)
	sqlDB, err := db.DB()
	if err != nil {
		panic(err)
	}

	// Connection pool tuning (highly recommended)
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)

	// the first group and shift design never reached production and its shifts table
	// has a different shape, so it has to go before the new one is migrated over it
	if err = dropLegacyFleetTables(db); err != nil {
		panic("failed to drop the legacy fleet tables: " + err.Error())
	}

	// user_type used to be 1 for a driver and 2 for a passenger. It has to become the
	// role name before AutoMigrate sees the column, or AutoMigrate turns the integers
	// into the strings "1" and "2" and the names are lost.
	if err = migrateUserTypesToRoles(db); err != nil {
		panic("failed to turn user types into roles: " + err.Error())
	}

	// Auto migrate models
	err = db.AutoMigrate(
		&User{},
		&UserRole{},
		&DriverProfile{},
		&PassengerProfile{},
		&AdminProfile{},
		&Vehicle{},
		&Ride{},
		&PassengerRating{},
		&DriverRating{},
		&ApprochInfo{},
		&RideTemplate{},
		&UserFCM{},
		&NotificationRequest{},
		&SMSFCM{},
		&MissingLocations{},
		&DriverDevice{},
		&BroadcastNotificationRequests{},
		&RideBooking{},
		&RideRequest{},
		&AnnouncementRequests{},
		&PlaceNotificationSetting{},
		&RecurringRideNotice{},
		&VerificationRequest{},
		&AgentProfile{},
		&AgentReferral{},
		&AgentEarning{},
		&AgentPayment{},
		&AgentBonusRate{},
		&AgentSupportMessage{},
		&UserIDCard{},
		&AuditLog{},
		&Complaint{},
		&ComplaintMessage{},
		&AppSetting{},

		&PassengerAvailability{},
		&PassengerAvailabilityLocation{},

		&PickDropService{},
		&PickDropDriver{},
		&PickDropVehicle{},
		&PickDropPassenger{},
		&PickDropAdvertisement{},
		&PickDropAdvertisementLocation{},
		&PickDropPassengerFee{},
		&PickDropFeePayment{},
		&PickDropDriverPayment{},

		&ShiftRequest{},
		&ShiftRequestLocation{},
		&Shift{},
		&ShiftLocation{},
		&ShiftPassenger{},
		&ShiftJoinRequest{},
		&ShiftOccurrence{},
		&ShiftAttendance{},
		&ShiftOccurrenceStop{},
		&ShiftAnnouncement{},

		&ChatGroup{},
		&ChatGroupMember{},
		&ChatRead{},
		&ChatMessage{},
		&ChatPoll{},
		&ChatPollOption{},
		&ChatPollVote{},
		&ChatPollTemplate{},
		&ChatGroupShift{},

		&DELVehicle{},
		&DELRide{},
		&DELChatGroup{},
		&DELChatMessage{},
		&DELChatRead{},
		&DELUser{},
		&DELPassengerAvailability{},
		&DELPassengerAvailabilityLocation{},
		&DELPickDropAdvertisement{},
		&DELPickDropAdvertisementLocation{},
		&DELShiftRequest{},
		&DELShiftRequestLocation{},
		&DELShift{},
		&DELShiftLocation{},
		&DELVerificationRequest{},
	)

	if err != nil {
		panic(err)
	}

	if db == nil {
		logger.LogFatal(constants.DEFAULT_SESSION, "failed to connect to postgres")
	}

	if err = migrateIdentityToUsers(db); err != nil {
		panic("failed to move drivers, passengers and admins onto users: " + err.Error())
	}

	// --- START: CQRS SEARCH OPTIMIZATION MIGRATION ---
	err = db.Transaction(func(tx *gorm.DB) error {
		// 1. Enable the Trigram extension for text matching
		if err := tx.Exec(`CREATE EXTENSION IF NOT EXISTS pg_trgm;`).Error; err != nil {
			return err
		}

		// 2. Create the dedicated, lightweight search table
		if err := tx.Exec(`
            CREATE TABLE IF NOT EXISTS ride_searches (
                ride_id TEXT PRIMARY KEY,
                start_location TEXT NOT NULL,
                end_location TEXT NOT NULL,
                route_points TEXT[] NOT NULL,
                start_datetime TEXT NOT NULL,
                available_seats INT NOT NULL,
                is_active BOOLEAN NOT NULL
            );
        `).Error; err != nil {
			return err
		}

		// 3. Create GIN and Trigram indexes for fast searches
		if err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_search_start_loc ON ride_searches USING gin (start_location gin_trgm_ops);`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_search_end_loc ON ride_searches USING gin (end_location gin_trgm_ops);`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_search_route_points ON ride_searches USING gin (route_points);`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_search_composite_filter ON ride_searches (is_active, available_seats, start_datetime);`).Error; err != nil {
			return err
		}

		// 4. Create the Sync Function (Handles Insert/Update and calculates remaining seats)
		if err := tx.Exec(`
            CREATE OR REPLACE FUNCTION sync_rides_to_search_replica()
            RETURNS TRIGGER AS $$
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
            $$ LANGUAGE plpgsql;
        `).Error; err != nil {
			return err
		}

		// 5. Create the Deletion Sync Function
		if err := tx.Exec(`
            CREATE OR REPLACE FUNCTION sync_delete_rides_to_search_replica()
            RETURNS TRIGGER AS $$
            BEGIN
                DELETE FROM ride_searches WHERE ride_id = OLD.id;
                RETURN OLD;
            END;
            $$ LANGUAGE plpgsql;
        `).Error; err != nil {
			return err
		}

		// 6. Bind the Sync Trigger (Drops existing first to prevent duplication errors)
		if err := tx.Exec(`DROP TRIGGER IF EXISTS trg_sync_rides ON rides;`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
            CREATE TRIGGER trg_sync_rides
            AFTER INSERT OR UPDATE ON rides
            FOR EACH ROW
            EXECUTE FUNCTION sync_rides_to_search_replica();
        `).Error; err != nil {
			return err
		}

		// 7. Bind the Delete Trigger
		if err := tx.Exec(`DROP TRIGGER IF EXISTS trg_sync_delete_rides ON rides;`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
            CREATE TRIGGER trg_sync_delete_rides
            AFTER DELETE ON rides
            FOR EACH ROW
            EXECUTE FUNCTION sync_delete_rides_to_search_replica();
        `).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
            INSERT INTO ride_searches (ride_id, start_location, end_location, route_points, start_datetime, available_seats, is_active)
            SELECT
                id,
                start_location,
                end_location,
                route_points,
                start_datetime,
                (number_of_seats - seats_taken),
                is_active
            FROM rides
            WHERE is_active = true
            ON CONFLICT (ride_id) DO UPDATE SET
                start_location = EXCLUDED.start_location,
                end_location = EXCLUDED.end_location,
                route_points = EXCLUDED.route_points,
                start_datetime = EXCLUDED.start_datetime,
                available_seats = EXCLUDED.available_seats,
                is_active = EXCLUDED.is_active;
        `).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
            DELETE FROM ride_searches
            WHERE NOT EXISTS (
                SELECT 1
                FROM rides
                WHERE rides.id = ride_searches.ride_id
                  AND rides.is_active = true
            );
        `).Error; err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		panic("failed to complete migration optimizations: " + err.Error())
	}
	// --- END: CQRS SEARCH OPTIMIZATION MIGRATION ---

	db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_rides_route_points
		ON rides
		USING GIN(route_points)
	`)

	// one open verification request per person, role and kind
	db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_verification_requests_open
		ON verification_requests (user_id, role, kind) WHERE status = 'pending'
	`)

	if err = createPickDropConstraints(db); err != nil {
		panic("failed to create the pick & drop constraints: " + err.Error())
	}

	// the driver's location update became shift announcements while shifts were
	// still in development, so its table goes and nothing in it is kept
	if err = db.Exec(`DROP TABLE IF EXISTS shift_driver_updates`).Error; err != nil {
		panic("failed to drop the retired driver updates: " + err.Error())
	}

	// a place alert looks settings up by any one of their places
	db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_place_notification_settings_places
		ON place_notification_settings
		USING GIN(places)
	`)

	return
}

// dropLegacyFleetTables removes the first group and shift design. It only ever runs
// against a database that still has that design, recognised by the old shifts table
// carrying a group_id column, so on production, which never had it, and on every
// boot after the first, it does nothing.
func dropLegacyFleetTables(db *gorm.DB) error {
	var legacyColumns int64
	if err := db.Raw(`
		SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND table_name = 'shifts'
		  AND column_name = 'group_id'
	`).Scan(&legacyColumns).Error; err != nil {
		return err
	}

	if legacyColumns == 0 {
		return nil
	}

	logger.LogWarning(constants.DEFAULT_SESSION, "dropping the legacy group and shift tables, they are replaced by pick & drop")

	return db.Exec(`
		DROP TABLE IF EXISTS
			shift_template_seats,
			shift_template_stops,
			shift_templates,
			shift_seats,
			shift_stops,
			shifts,
			group_passengers,
			group_vehicles,
			group_members,
			groups,
			role_permissions,
			permissions,
			roles,
			del_roles,
			passenger_location_preferences,
			del_passenger_location_preferences
	`).Error
}

// createPickDropConstraints puts the rules the business depends on into the database
// itself, so they hold even if two requests race past the checks in the code:
// one open membership per driver and vehicle, one open membership per passenger per
// service (a passenger is free to belong to several services at once, just not to
// the same one twice), one active service per owner, one active place per passenger
// per shift, never more passengers than seats, one trip under way at a time for a
// driver, a vehicle and a shift, and no payment of nothing. Everything here is
// idempotent.
func createPickDropConstraints(db *gorm.DB) error {
	statements := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_pick_drop_services_active_owner
			ON pick_drop_services (owner_driver_id) WHERE status = 'active'`,
		// a service made before share links existed gets its code here, opaque like the
		// ones new services are given, and no two services ever share one
		`UPDATE pick_drop_services SET share_code = substr(md5(id), 1, 11) WHERE COALESCE(share_code, '') = ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_pick_drop_services_share_code
			ON pick_drop_services (share_code) WHERE share_code <> ''`,
		// the same for advertisements
		`UPDATE pick_drop_advertisements SET share_code = substr(md5(id), 1, 11) WHERE COALESCE(share_code, '') = ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_pick_drop_advertisements_share_code
			ON pick_drop_advertisements (share_code) WHERE share_code <> ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_pick_drop_drivers_open
			ON pick_drop_drivers (driver_id) WHERE status IN ('pending', 'approved')`,
		// replaces idx_pick_drop_passengers_open (one open row per passenger, full
		// stop), now that a passenger may hold one open row per service instead
		`DROP INDEX IF EXISTS idx_pick_drop_passengers_open`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_pick_drop_passengers_open_per_service
			ON pick_drop_passengers (passenger_id, service_id) WHERE status IN ('pending', 'approved')`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_pick_drop_vehicles_open
			ON pick_drop_vehicles (vehicle_id) WHERE status IN ('pending', 'approved')`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_shift_passengers_active
			ON shift_passengers (shift_id, passenger_id) WHERE status = 'active'`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_shift_join_requests_pending
			ON shift_join_requests (shift_id, passenger_id) WHERE status = 'pending'`,
		`CREATE INDEX IF NOT EXISTS idx_shifts_days_of_week ON shifts USING gin (days_of_week)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_shift_occurrences_in_transit_driver
			ON shift_occurrences (driver_id) WHERE status = 'in_transit'`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_shift_occurrences_in_transit_vehicle
			ON shift_occurrences (vehicle_id) WHERE status = 'in_transit'`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_shift_occurrences_in_transit_shift
			ON shift_occurrences (shift_id) WHERE status = 'in_transit'`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_group_members_open
			ON chat_group_members (group_id, user_id) WHERE status IN ('pending', 'approved')`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_messages_client_id
			ON chat_messages (group_id, sender_id, client_message_id) WHERE client_message_id <> ''`,
		`ALTER TABLE chat_messages ADD COLUMN IF NOT EXISTS seq BIGSERIAL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_messages_seq ON chat_messages (seq)`,
		`CREATE INDEX IF NOT EXISTS idx_chat_messages_group_seq ON chat_messages (group_id, seq)`,
		// a ride has one chat of its own, and any number of one to one inquiry chats
		`DROP INDEX IF EXISTS idx_chat_groups_ride`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_groups_ride_chat ON chat_groups (ride_id) WHERE ride_id <> '' AND passenger_id = ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_groups_ride_inquiry ON chat_groups (ride_id, passenger_id) WHERE passenger_id <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_chat_groups_inquirer ON chat_groups (passenger_id, created_at) WHERE passenger_id <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_pick_drop_ads_route_points ON pick_drop_advertisements USING gin (route_points)`,
		`CREATE INDEX IF NOT EXISTS idx_pick_drop_ads_start_loc ON pick_drop_advertisements USING gin (start_location gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_pick_drop_ads_end_loc ON pick_drop_advertisements USING gin (end_location gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_shift_requests_route_points ON shift_requests USING gin (route_points)`,
		`CREATE INDEX IF NOT EXISTS idx_shift_requests_start_loc ON shift_requests USING gin (start_location gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_shift_requests_end_loc ON shift_requests USING gin (end_location gin_trgm_ops)`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_shifts_occupied_seats') THEN
				ALTER TABLE shifts ADD CONSTRAINT chk_shifts_occupied_seats
					CHECK (occupied_seats >= 0 AND occupied_seats <= seat_capacity);
			END IF;
		END $$`,
		// an agent is paid once for the same thing, however many times it is reported
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_earnings_once
			ON agent_earnings (agent_id, kind, ref_id) WHERE ref_id <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_agent_support_unread
			ON agent_support_messages (agent_id, created_at) WHERE sender = 'agent' AND admin_read_at IS NULL`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_agent_earnings_amount') THEN
				ALTER TABLE agent_earnings ADD CONSTRAINT chk_agent_earnings_amount CHECK (amount > 0);
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_agent_payments_amount') THEN
				ALTER TABLE agent_payments ADD CONSTRAINT chk_agent_payments_amount CHECK (amount > 0);
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_agent_bonus_rates_amounts') THEN
				ALTER TABLE agent_bonus_rates ADD CONSTRAINT chk_agent_bonus_rates_amounts
					CHECK (registration_bonus >= 0 AND activity_bonus >= 0 AND period_days >= 0 AND activity_cap >= 0);
			END IF;
		END $$`,
		// a payment is always some money, a fee may be zero to say there is none
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_pick_drop_fee_payments_amount') THEN
				ALTER TABLE pick_drop_fee_payments ADD CONSTRAINT chk_pick_drop_fee_payments_amount CHECK (amount > 0);
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_pick_drop_driver_payments_amount') THEN
				ALTER TABLE pick_drop_driver_payments ADD CONSTRAINT chk_pick_drop_driver_payments_amount CHECK (amount > 0);
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_pick_drop_passenger_fees_amount') THEN
				ALTER TABLE pick_drop_passenger_fees ADD CONSTRAINT chk_pick_drop_passenger_fees_amount CHECK (amount >= 0);
			END IF;
		END $$`,
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

// migrateIdentityToUsers moves the three old identity tables onto the one users table
// and its per role tables. It runs once, inside a single transaction, and recognises
// that it has already run by the old tables no longer being there: the last thing it
// does is rename them out of the way, so a second boot finds nothing and returns.
//
// Ids are preserved, which is what keeps every rides.driver_id, vehicles.driver_id,
// shift_passengers.passenger_id and the rest pointing at the right person without
// being touched. The one case where an id cannot be preserved is a mobile number that
// was registered as a driver and, separately, as a passenger: that is one person with
// two rows and now has to become one user. The driver's id wins, because far more
// rows hang off it, and every passenger_id column in the database is rewritten from
// the passenger's old id to it. Those columns are found by asking the catalogue
// rather than being listed here, so a table added later is migrated too.
//
// Where the two rows disagree, the driver's row wins for name and password and the
// passenger's fills in what the driver never had, gender, which drivers were asked
// for at registration and then never stored.
func migrateIdentityToUsers(db *gorm.DB) error {
	var legacyTables int64
	if err := db.Raw(`
		SELECT COUNT(*) FROM information_schema.tables
		WHERE table_schema = current_schema()
		  AND table_name IN ('drivers', 'passengers', 'admins')
	`).Scan(&legacyTables).Error; err != nil {
		return err
	}

	if legacyTables == 0 {
		return nil
	}

	logger.LogWarning(constants.DEFAULT_SESSION, "moving drivers, passengers and admins onto the users table")

	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`CREATE EXTENSION IF NOT EXISTS pgcrypto`).Error; err != nil {
			return err
		}

		hasTable := func(name string) (bool, error) {
			var count int64
			err := tx.Raw(`
				SELECT COUNT(*) FROM information_schema.tables
				WHERE table_schema = current_schema() AND table_name = ?
			`, name).Scan(&count).Error

			return count > 0, err
		}

		drivers, err := hasTable("drivers")
		if err != nil {
			return err
		}

		if drivers {
			// a driver becomes a user keeping their id, an active driver role and a
			// driver profile carrying the pin and rating that only drivers have
			if err := tx.Exec(`
				INSERT INTO users (id, mobile, name, gender, password, status, update_by, created_at, updated_at)
				SELECT id, driver_mobile, driver_name, '', password, status, update_by, created_at, updated_at
				FROM drivers
				ON CONFLICT (id) DO NOTHING
			`).Error; err != nil {
				return err
			}

			if err := tx.Exec(`
				INSERT INTO user_roles (id, user_id, role, status, update_by, created_at, updated_at)
				SELECT gen_random_uuid()::text, id, ?, status, update_by, created_at, updated_at
				FROM drivers
				ON CONFLICT (user_id, role) DO NOTHING
			`, constants.Role_Driver).Error; err != nil {
				return err
			}

			if err := tx.Exec(`
				INSERT INTO driver_profiles (user_id, pin, rating, number_of_votes, created_at, updated_at)
				SELECT id, pin, rating, number_of_votes, created_at, updated_at
				FROM drivers
				ON CONFLICT (user_id) DO NOTHING
			`).Error; err != nil {
				return err
			}
		}

		passengers, err := hasTable("passengers")
		if err != nil {
			return err
		}

		if passengers {
			// the numbers that were registered twice, once as a driver and once as a
			// passenger. Everything pointing at the passenger's id has to be moved
			// onto the user that already exists under the driver's id.
			if err := tx.Exec(`
				CREATE TEMPORARY TABLE merged_passengers ON COMMIT DROP AS
				SELECT p.id AS old_id, u.id AS user_id, p.gender
				FROM passengers p
				JOIN users u ON u.mobile = p.passenger_mobile AND u.id <> p.id
			`).Error; err != nil {
				return err
			}

			var passengerColumns []string
			if err := tx.Raw(`
				SELECT table_name FROM information_schema.columns
				WHERE table_schema = current_schema()
				  AND column_name = 'passenger_id'
				  AND table_name NOT IN ('passengers', 'del_passengers')
			`).Scan(&passengerColumns).Error; err != nil {
				return err
			}

			for _, table := range passengerColumns {
				if err := tx.Exec(fmt.Sprintf(`
					UPDATE %s target SET passenger_id = merged.user_id
					FROM merged_passengers merged
					WHERE target.passenger_id = merged.old_id
				`, pq.QuoteIdentifier(table))).Error; err != nil {
					return err
				}
			}

			// notifications are addressed by user_id with the role beside it, so they
			// are found by that pair rather than by a passenger_id column.
			// migrateUserTypesToRoles has already run by now, so the column holds the
			// role name rather than the number it used to.
			if err := tx.Exec(`
				UPDATE notification_requests target SET user_id = merged.user_id
				FROM merged_passengers merged
				WHERE target.user_id = merged.old_id AND target.user_type = ?
			`, constants.Role_Passenger).Error; err != nil {
				return err
			}

			// a merged person keeps the driver's name and password and finally gets
			// the gender the passenger registration asked for
			if err := tx.Exec(`
				UPDATE users SET gender = merged.gender, updated_at = NOW()
				FROM merged_passengers merged
				WHERE users.id = merged.user_id AND users.gender = ''
			`).Error; err != nil {
				return err
			}

			// everybody who was only ever a passenger becomes a user keeping their id
			if err := tx.Exec(`
				INSERT INTO users (id, mobile, name, gender, password, status, update_by, created_at, updated_at)
				SELECT p.id, p.passenger_mobile, p.passenger_name, p.gender, p.password, p.status, p.update_by, p.created_at, p.updated_at
				FROM passengers p
				WHERE NOT EXISTS (SELECT 1 FROM merged_passengers m WHERE m.old_id = p.id)
				ON CONFLICT (id) DO NOTHING
			`).Error; err != nil {
				return err
			}

			if err := tx.Exec(`
				INSERT INTO user_roles (id, user_id, role, status, update_by, created_at, updated_at)
				SELECT gen_random_uuid()::text, COALESCE(m.user_id, p.id), ?, p.status, p.update_by, p.created_at, p.updated_at
				FROM passengers p
				LEFT JOIN merged_passengers m ON m.old_id = p.id
				ON CONFLICT (user_id, role) DO NOTHING
			`, constants.Role_Passenger).Error; err != nil {
				return err
			}

			if err := tx.Exec(`
				INSERT INTO passenger_profiles (user_id, created_at, updated_at)
				SELECT COALESCE(m.user_id, p.id), p.created_at, p.updated_at
				FROM passengers p
				LEFT JOIN merged_passengers m ON m.old_id = p.id
				ON CONFLICT (user_id) DO NOTHING
			`).Error; err != nil {
				return err
			}
		}

		admins, err := hasTable("admins")
		if err != nil {
			return err
		}

		if admins {
			// an admin has no mobile number, they are known by the username that moves
			// into their own profile table
			if err := tx.Exec(`
				INSERT INTO users (id, mobile, name, gender, password, status, created_at, updated_at)
				SELECT id, NULL, username, '', password, ?, created_at, updated_at
				FROM admins
				ON CONFLICT (id) DO NOTHING
			`, constants.Status_Active).Error; err != nil {
				return err
			}

			if err := tx.Exec(`
				INSERT INTO user_roles (id, user_id, role, status, created_at, updated_at)
				SELECT gen_random_uuid()::text, id, ?, ?, created_at, updated_at
				FROM admins
				ON CONFLICT (user_id, role) DO NOTHING
			`, constants.Role_Admin, constants.Status_Active).Error; err != nil {
				return err
			}

			if err := tx.Exec(`
				INSERT INTO admin_profiles (user_id, username, created_at, updated_at)
				SELECT id, username, created_at, updated_at
				FROM admins
				ON CONFLICT (user_id) DO NOTHING
			`).Error; err != nil {
				return err
			}
		}

		// the archives of accounts that were already deleted, so that history survives
		if err := migrateDeletedIdentities(tx); err != nil {
			return err
		}

		// The old design had gorm relations hanging off those tables, and the foreign
		// keys they created still point at them. Renaming the table takes the
		// constraint with it, so vehicles would go on being tied to a table nothing
		// writes to any more and every new vehicle would be refused. They go first.
		var staleConstraints []struct {
			TableName      string
			ConstraintName string
		}
		if err := tx.Raw(`
			SELECT rel.relname AS table_name, con.conname AS constraint_name
			FROM pg_constraint con
			JOIN pg_class rel ON rel.oid = con.conrelid
			JOIN pg_class ref ON ref.oid = con.confrelid
			WHERE con.contype = 'f'
			  AND ref.relname IN ('drivers', 'passengers', 'admins', 'del_drivers', 'del_passengers')
		`).Scan(&staleConstraints).Error; err != nil {
			return err
		}

		for _, stale := range staleConstraints {
			if err := tx.Exec(fmt.Sprintf(`ALTER TABLE %s DROP CONSTRAINT IF EXISTS %s`,
				pq.QuoteIdentifier(stale.TableName), pq.QuoteIdentifier(stale.ConstraintName))).Error; err != nil {
				return err
			}
		}

		// nothing reads the old tables from here on, they are kept under another name
		// so the data is still there to look at, and so this migration knows it is done
		for _, table := range []string{"drivers", "passengers", "admins", "del_drivers", "del_passengers"} {
			exists, err := hasTable(table)
			if err != nil {
				return err
			}

			if !exists {
				continue
			}

			legacyExists, err := hasTable("legacy_" + table)
			if err != nil {
				return err
			}

			if legacyExists {
				// a previous run already renamed this table away and folded its rows
				// into users/roles/profiles; what's here now is a same-named table
				// AutoMigrate recreated empty (e.g. another branch run against this
				// database), so it's dropped rather than fought over for the rename
				if err := tx.Exec(fmt.Sprintf(`DROP TABLE %s`, pq.QuoteIdentifier(table))).Error; err != nil {
					return err
				}
				continue
			}

			if err := tx.Exec(fmt.Sprintf(`ALTER TABLE %s RENAME TO %s`,
				pq.QuoteIdentifier(table), pq.QuoteIdentifier("legacy_"+table))).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

// migrateDeletedIdentities folds the two archives of deleted accounts into del_users,
// so that a number that was deleted as a driver and as a passenger reads as the one
// person it was.
func migrateDeletedIdentities(tx *gorm.DB) error {
	var archives int64
	if err := tx.Raw(`
		SELECT COUNT(*) FROM information_schema.tables
		WHERE table_schema = current_schema()
		  AND table_name IN ('del_drivers', 'del_passengers')
	`).Scan(&archives).Error; err != nil {
		return err
	}

	if archives == 0 {
		return nil
	}

	statements := []struct {
		table string
		query string
	}{
		{"del_drivers", `
			INSERT INTO del_users (id, mobile, name, gender, password, status, roles, deleted_by, created_at, updated_at)
			SELECT id, driver_mobile, driver_name, '', password, status, ?, update_by, created_at, updated_at
			FROM del_drivers
			ON CONFLICT (id) DO NOTHING`},
		{"del_passengers", `
			INSERT INTO del_users (id, mobile, name, gender, password, status, roles, deleted_by, created_at, updated_at)
			SELECT id, passenger_mobile, passenger_name, gender, password, status, ?, update_by, created_at, updated_at
			FROM del_passengers
			ON CONFLICT (id) DO NOTHING`},
	}

	roles := map[string]string{"del_drivers": constants.Role_Driver, "del_passengers": constants.Role_Passenger}

	for _, statement := range statements {
		var exists int64
		if err := tx.Raw(`
			SELECT COUNT(*) FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_name = ?
		`, statement.table).Scan(&exists).Error; err != nil {
			return err
		}

		if exists == 0 {
			continue
		}

		if err := tx.Exec(statement.query, roles[statement.table]).Error; err != nil {
			return err
		}
	}

	return nil
}

// the numbers user_type held before roles had names
const (
	legacyUserTypeDriver    = 1
	legacyUserTypePassenger = 2
)

// migrateUserTypesToRoles turns every user_type column from the old 1 and 2 into the
// role name. The columns are found in the catalogue, so a table that grows one later
// is migrated with the rest, and a column already carrying text is left alone.
func migrateUserTypesToRoles(tx *gorm.DB) error {
	var tables []string
	if err := tx.Raw(`
		SELECT table_name FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND column_name = 'user_type'
		  AND data_type IN ('integer', 'bigint', 'smallint')
	`).Scan(&tables).Error; err != nil {
		return err
	}

	for _, table := range tables {
		name := pq.QuoteIdentifier(table)

		if err := tx.Exec(fmt.Sprintf(`
			ALTER TABLE %s ALTER COLUMN user_type TYPE TEXT USING (
				CASE user_type
					WHEN %d THEN '%s'
					WHEN %d THEN '%s'
					ELSE ''
				END
			)
		`, name, legacyUserTypeDriver, constants.Role_Driver, legacyUserTypePassenger, constants.Role_Passenger)).Error; err != nil {
			return err
		}
	}

	return nil
}
