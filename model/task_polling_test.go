package model

import (
    "fmt"
    "os"
    "testing"
    "time"

    "github.com/glebarez/sqlite"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
    "gorm.io/driver/mysql"
    "gorm.io/driver/postgres"
    "gorm.io/gorm"
    "gorm.io/gorm/schema"
)

func TestTaskPollingEligibility(t *testing.T) {
    for _, dialect := range []string{"sqlite","mysql","postgres"} {
        t.Run(dialect,func(t *testing.T){
            var driver gorm.Dialector
            switch dialect {
            case "sqlite":
                driver = sqlite.Open(":memory:")
            case "mysql":
                dsn := os.Getenv("TEST_MYSQL_DSN")
                if dsn=="" {t.Skip("TEST_MYSQL_DSN is not configured")}
                driver = mysql.Open(dsn)
            case "postgres":
                dsn := os.Getenv("TEST_POSTGRES_DSN")
                if dsn=="" {t.Skip("TEST_POSTGRES_DSN is not configured")}
                driver = postgres.Open(dsn)
            }
            // Use an isolated task table even when the suite shares a test DB.
            db,err:=gorm.Open(driver,&gorm.Config{NamingStrategy:schema.NamingStrategy{TablePrefix:fmt.Sprintf("poll_%d_",time.Now().UnixNano())}})
            require.NoError(t,err)
            sqlDB,err:=db.DB()
            require.NoError(t,err)
            t.Cleanup(func(){require.NoError(t,sqlDB.Close())})
            previous:=DB
            DB=db
            t.Cleanup(func(){DB=previous})
            require.NoError(t,db.AutoMigrate(&Task{}))
            t.Cleanup(func(){require.NoError(t,db.Migrator().DropTable(&Task{}))})
            var version string
            versionQuery:="SELECT version()"
            if dialect=="sqlite" {versionQuery="SELECT sqlite_version()"}
            require.NoError(t,db.Raw(versionQuery).Scan(&version).Error)
            t.Logf("%s version %s",dialect,version)
            for _,status:=range []TaskStatus{TaskStatusSuccess, TaskStatusFailure}{
                require.NoError(t,db.Create(&Task{Status:status,Progress:"70%",SubmitTime:100}).Error)
            }
            assert.False(t,HasUnfinishedSyncTasks())
            staleProgress:=&Task{TaskID:"unfinished",Status:TaskStatusInProgress,Progress:"100%",SubmitTime:100,UpdatedAt:110}
            require.NoError(t,db.Create(staleProgress).Error)
            assert.True(t,HasUnfinishedSyncTasks())
            expired:=GetTimedOutUnfinishedTasks(200,1)
            require.Len(t,expired,1)
            assert.Equal(t,staleProgress.ID,expired[0].ID)
            later:=&Task{TaskID:"waiting",Status:TaskStatusQueued,Progress:"20%",SubmitTime:90,UpdatedAt:95}
            require.NoError(t,db.Create(later).Error)
            pending:=GetAllUnFinishSyncTasks(1)
            require.Len(t,pending,1)
            assert.Equal(t,later.ID,pending[0].ID)
            original:=staleProgress.Status
            staleProgress.Status=TaskStatusSuccess
            won,err:=staleProgress.UpdateWithStatus(original)
            require.NoError(t,err)
            assert.True(t,won)
            expired[0].Status=TaskStatusFailure
            won,err=expired[0].UpdateWithStatus(original)
            require.NoError(t,err)
            assert.False(t,won)
            var reloaded Task
            require.NoError(t,db.First(&reloaded,staleProgress.ID).Error)
            assert.EqualValues(t,TaskStatusSuccess,reloaded.Status)
        })
    }
}
